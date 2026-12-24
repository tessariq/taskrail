package durablefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// DirectoryWithinAny reports whether the existing directory dir is one of bases
// or lies beneath one. It compares directory identities as well as paths, so
// letter case, Windows short names, and second mounts of the same directory do
// not hide the relation (T-433). A base that does not exist, or that this
// process may not list and so could not have opened dir through, contains
// nothing; any other failure to identify a base is returned. The path of dir
// must not pass through a symbolic link, which binding it with OpenExternal
// ensures.
func DirectoryWithinAny(dir string, bases []string) (bool, error) {
	ancestors, err := ancestorIdentities(dir)
	if err != nil {
		return false, err
	}
	var searched []string
	for _, base := range bases {
		if lexicallyWithin(dir, base) {
			return true, nil
		}
		identity, err := pathIdentity(base)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			continue
		}
		if err != nil {
			return false, err
		}
		if slices.Contains(ancestors, identity) {
			return true, nil
		}
		if mayMountInside(dir, base, ancestors[0], identity) {
			searched = append(searched, base)
		}
	}
	for i, base := range searched {
		if slices.ContainsFunc(searched[:i], func(earlier string) bool { return lexicallyWithin(base, earlier) }) {
			continue
		}
		found, err := treeContains(base, ancestors[0])
		if found || err != nil {
			return found, err
		}
	}
	return false, nil
}

// ancestorIdentities lists dir and every directory above it, nearest first. It
// leaves out an ancestor this process may not list, such as the root of a
// Windows share: the same directory could not be opened as a base either.
func ancestorIdentities(dir string) ([]Identity, error) {
	identity, err := pathIdentity(dir)
	if err != nil {
		return nil, err
	}
	identities := []Identity{identity}
	for parent := filepath.Dir(dir); parent != dir; dir, parent = parent, filepath.Dir(parent) {
		identity, err := pathIdentity(parent)
		if errors.Is(err, fs.ErrPermission) {
			continue
		}
		if err != nil {
			return nil, err
		}
		identities = append(identities, identity)
	}
	return identities, nil
}

// pathIdentity drops the mount evidence: two mounts of one directory are the
// same place to write to.
func pathIdentity(path string) (Identity, error) {
	file, err := os.Open(path)
	if err != nil {
		return Identity{}, err
	}
	defer file.Close()
	identity, _, err := nativeIdentity(file)
	identity.Mount = 0
	return identity, err
}

// mayMountInside reports whether dir could be a directory inside base that is
// reachable without passing through base, which its ancestors cannot show. A
// Linux bind mount does that in either direction, such as a container that
// mounts repo/out at /out. On Windows a second drive or share name does.
func mayMountInside(dir, base string, dirIdentity, baseIdentity Identity) bool {
	if runtime.GOOS == "linux" {
		return true
	}
	return dirIdentity.Volume == baseIdentity.Volume &&
		!strings.EqualFold(filepath.VolumeName(dir), filepath.VolumeName(base))
}

// treeContains searches base for the directory with the given identity. It skips
// subdirectories it cannot open, because one private directory or dead network
// mount in a repository must not refuse every destination outside it.
func treeContains(base string, want Identity) (bool, error) {
	found := false
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return skipBelow(base, path, err)
		}
		if !entry.IsDir() {
			return nil
		}
		identity, err := pathIdentity(path)
		if err != nil {
			return skipBelow(base, path, err)
		}
		if identity == want {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found, err
}

func skipBelow(base, path string, err error) error {
	if path == base {
		return err
	}
	return fs.SkipDir
}

func lexicallyWithin(path, base string) bool {
	relative, err := filepath.Rel(base, path)
	return err == nil && filepath.IsLocal(relative)
}
