package durablefs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
)

const stagedPrefix = ".taskrail-durable-"

var stagedNamePattern = regexp.MustCompile(`^\.taskrail-durable-[0-9a-f]{32}$`)

// unfinished takes the place of the digest in the name of a file that is still
// being written. A kill can leave any part of its bytes, which no digest matches.
const unfinished = "unfinished"

// stagedName names a file so that a later recovery can prove from the name alone
// which transaction staged it and whether its bytes are still the staged ones. A
// kill can come before anything else about the file is recorded (T-513).
func stagedName(transactionID, digest string) (string, error) {
	var nonce [4]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	owner := stagedPrefix + hex.EncodeToString(nonce[:]) + stagedTag(transactionID, nonce[:], "")
	return owner + stagedTag(transactionID, nonce[:], digest), nil
}

func stagedTag(transactionID string, nonce []byte, digest string) string {
	return digestOf(fmt.Appendf(nil, "%s\x00%x\x00%s", transactionID, nonce, digest))[:12]
}

// stagedBy reports whether transactionID staged a file under this name, and
// whether it staged exactly the bytes with this digest, or marked it unfinished.
func stagedBy(transactionID, name, digest string) (owned, unchanged bool) {
	if !stagedNamePattern.MatchString(name) {
		return false, false
	}
	value := name[len(stagedPrefix):]
	nonce, _ := hex.DecodeString(value[:8])
	return value[8:20] == stagedTag(transactionID, nonce, ""), value[20:] == stagedTag(transactionID, nonce, digest)
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// halfPublished reports whether leaf and one of names are the staged and the final
// name of one file, which a killed Publish leaves. That is one file of one writer,
// not a link that something else depends on, so observing it must not refuse the
// recovery that removes the staged name (T-513).
func halfPublished(parent *os.Root, names []string, leaf string, identity Identity) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		if stagedNamePattern.MatchString(name) == stagedNamePattern.MatchString(leaf) {
			return false
		}
		other, _, regular, err := regularIdentity(parent, name)
		return err == nil && regular && other == identity
	})
}

// regularIdentity opens nothing but a regular file: opening a pipe could block.
func regularIdentity(parent *os.Root, name string) (identity Identity, links uint64, regular bool, err error) {
	info, err := parent.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return Identity{}, 0, false, err
	}
	file, err := openObserved(parent, name, false)
	if err != nil {
		return Identity{}, 0, false, err
	}
	defer file.Close()
	identity, links, err = nativeIdentity(file)
	return identity, links, err == nil, err
}

// SweepStaged finds the files that killed publications of the owning transaction
// left in dir, and removes them when apply is set. The name proves the owner. The
// names of older builds prove nothing, so there the file must also have one of the
// final names that the transaction publishes in dir; nil means any name. A removal
// must also lose no byte: the file has another name, is empty or unfinished, or
// holds exactly the bytes that were staged. Files of anyone else stay, and a staged
// file with other bytes is an error, because only a person can judge it.
func (r *Root) SweepStaged(dir string, published []string, apply bool) (found int, err error) {
	if err := r.authorize(); err != nil {
		return 0, err
	}
	parent, _, _, err := r.bindParent(path.Join(dir, stagedPrefix))
	if err != nil {
		return 0, err
	}
	defer parent.Close()
	index, err := readNameIndex(parent)
	if err != nil {
		return 0, err
	}
	if published == nil {
		published = index.names
	}
	for _, name := range index.names {
		leftover, err := r.stagedLeftover(parent, index, published, name)
		if err != nil {
			return found, fmt.Errorf("%s: %w", filepath.Join(r.handle.Name(), filepath.FromSlash(dir), name), err)
		}
		if !leftover {
			continue
		}
		found++
		if !apply {
			continue
		}
		if err := parent.Remove(name); err != nil {
			return found, err
		}
	}
	if found == 0 || !apply {
		return found, nil
	}
	return found, barrier(BarrierDirectory, func() error { return syncDirectory(parent) })
}

func (r *Root) stagedLeftover(parent *os.Root, index nameIndex, published []string, name string) (bool, error) {
	if !stagedNamePattern.MatchString(name) {
		return false, nil
	}
	identity, links, regular, err := regularIdentity(parent, name)
	if err != nil || !regular {
		return false, err
	}
	owned, _ := stagedBy(r.transactionID(), name, "")
	if links > 1 && (owned || halfPublished(parent, published, name, identity)) {
		return true, nil
	}
	if !owned {
		return false, nil
	}
	if _, partial := stagedBy(r.transactionID(), name, unfinished); partial {
		return true, nil
	}
	snapshot, err := observeIndexedFile(parent, index, name)
	if err != nil {
		return false, err
	}
	if _, unchanged := stagedBy(r.transactionID(), name, snapshot.SHA256); unchanged || snapshot.SHA256 == digestOf(nil) {
		return true, nil
	}
	return false, fmt.Errorf("%w: this temporary file of the interrupted command no longer holds what the command wrote, so it is kept; move only this file to another place", ErrConflict)
}

func (r *Root) transactionID() string {
	if id := r.own.Owner().TransactionID; id != nil {
		return *id
	}
	return ""
}
