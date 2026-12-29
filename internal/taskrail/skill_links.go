package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// skillObstacles are the entries on the way to packaged skills that a transaction cannot
// pass. Each command found them at another point, after a write or as a bare Git status, and
// no message said how to go on (T-595).
type skillObstacles struct {
	links []skillLink
	file  string // the first file in place of a directory
}

type skillLink struct {
	path, target string
	to           string // the target below the repository root, to compare it with other links
}

func newSkillLink(root, reported, target string) skillLink {
	physical := target
	if !filepath.IsAbs(target) {
		physical = filepath.Join(root, filepath.FromSlash(path.Dir(reported)), target)
	}
	// Only the parent, because the target can be another link in the list.
	physical = filepath.Join(physicalPath(filepath.Dir(physical)), filepath.Base(physical))
	return skillLink{path: reported, target: filepath.ToSlash(target), to: relPath(root, physical)}
}

func (l skillLink) leadsTo(other skillLink) bool {
	return l != other && (strings.HasPrefix(l.to+"/", other.path+"/") || strings.HasPrefix(other.path+"/", l.to+"/"))
}

// outerFirst lists a link before the ones it leads to. The steps restore in this order and
// replace in the opposite one; otherwise restoring a link would remove one that is back.
func outerFirst(links []skillLink) []skillLink {
	remaining := slices.Clone(links)
	ordered := make([]skillLink, 0, len(links))
	for len(remaining) > 0 {
		next := slices.IndexFunc(remaining, func(link skillLink) bool {
			return !slices.ContainsFunc(remaining, func(other skillLink) bool { return other.leadsTo(link) })
		})
		next = max(next, 0) // Links in a circle have no order.
		ordered = append(ordered, remaining[next])
		remaining = slices.Delete(remaining, next, next+1)
	}
	return ordered
}

// packagedSkillDestinations lists every packaged file in both assistant roots.
func packagedSkillDestinations() ([]string, error) {
	files, err := packagedSkillFiles()
	if err != nil {
		return nil, err
	}
	var destinations []string
	for _, target := range shippableSkillTargets {
		for _, rel := range files {
			destinations = append(destinations, path.Join(filepath.ToSlash(target), rel))
		}
	}
	return destinations, nil
}

func findSkillObstacles(root string, destinations []string) skillObstacles {
	var found skillObstacles
	for _, destination := range destinations {
		found.inspect(root, destination)
	}
	return found
}

// inspect records the first obstacle on the way to destination. An entry that cannot be
// read is left to the command that needs it.
func (o *skillObstacles) inspect(root, destination string) {
	components := strings.Split(destination, "/")
	for i := range components {
		reported := path.Join(components[:i+1]...)
		physical := filepath.Join(root, filepath.FromSlash(reported))
		info, err := os.Lstat(physical)
		if err != nil {
			return
		}
		if target, linked := linkTarget(physical, info); linked {
			link := newSkillLink(root, reported, target)
			if !slices.Contains(o.links, link) {
				o.links = append(o.links, link)
			}
			return
		}
		if i < len(components)-1 && !info.IsDir() {
			if o.file == "" {
				o.file = reported
			}
			return
		}
	}
}

// linkTarget also recognizes a Windows junction, which Go reports as an irregular file.
func linkTarget(name string, info fs.FileInfo) (string, bool) {
	if info.IsDir() || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return "", false
	}
	target, err := os.Readlink(name)
	return target, err == nil
}

// refuseLinks names steps that keep the link. Deleting it is not enough: the upgrade would
// leave the skills behind it at the old version, and a local refresh creates none. The steps
// are words instead of commands, because Windows has several shells and two kinds of links.
func (o skillObstacles) refuseLinks() error {
	if len(o.links) == 0 {
		return nil
	}
	named := make([]string, 0, len(o.links))
	for _, link := range outerFirst(o.links) {
		named = append(named, fmt.Sprintf("%q links to %q", link.path, link.target))
	}
	return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf(
		"skills cannot be managed through a link: %s. To keep each link: (1) from the last link to the first, delete only the link, and put a copy of what it led to in its place, if that exists; links inside the copy must still lead to the same place; (2) run the command again, and apply the change if it is a preview; (3) from the first link to the last, move what is now in its place to where it led (if that is a link that is not listed, to where that one leads), replace what is there, create the link again, and change back links that you adjusted. Commit only after the last step",
		strings.Join(named, ", ")))
}

func (o skillObstacles) refuse() error {
	if err := o.refuseLinks(); err != nil || o.file == "" {
		return err
	}
	return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf(
		"%q is not a directory, so Taskrail cannot install skills there; move it to another place, and run the command again", o.file))
}

// refuseLinksToInstalledSkills serves the upgrade, which leaves an assistant directory
// without skills alone; addNewSkills checks the way to the ones that it adds.
func refuseLinksToInstalledSkills(root string) error {
	destinations, err := packagedSkillDestinations()
	if err != nil {
		return err
	}
	installed := slices.DeleteFunc(destinations, func(destination string) bool {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(destination)))
		return isAbsent(err)
	})
	return findSkillObstacles(root, installed).refuseLinks()
}

// refuseLinkedSkillDirectories serves the promotion. Git cannot answer for a path behind a
// linked directory, but it can for a linked file, which a promotion leaves alone if tracked.
func refuseLinkedSkillDirectories(root string) error {
	destinations, err := packagedSkillDestinations()
	if err != nil {
		return err
	}
	for i, destination := range destinations {
		destinations[i] = path.Dir(destination)
	}
	return findSkillObstacles(root, destinations).refuseLinks()
}

// refuseSkillWrites judges a candidate that includes skills. Current skills behind a link
// are fine while nothing is published; otherwise the obstacle explains planErr.
func (s *Service) refuseSkillWrites(tx initTransaction, planErr error) error {
	if planErr == nil && len(tx.published) == 0 {
		return nil
	}
	if err := s.refuseSkillObstacles(); err != nil {
		return err
	}
	return planErr
}

func (s *Service) refuseSkillObstacles() error {
	destinations, err := packagedSkillDestinations()
	if err != nil {
		return err
	}
	return findSkillObstacles(s.paths.RepoRoot, destinations).refuse()
}

// isAbsent also covers a path below a file, which Windows reports as absent and other
// systems do not.
func isAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
