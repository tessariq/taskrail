package taskrail

import (
	"bytes"
	"fmt"

	"github.com/tessariq/taskrail/internal/durabletx"
)

// releasedSkillDigests are the exact files the v0.4.0 release installed. Every
// v0.4.0 repository goes through the layout 2 upgrade, which would otherwise
// back up each untouched copy beside the few edited ones (T-512).
var releasedSkillDigests = map[string]string{
	"autonomous-backlog/SKILL.md":     "7c7811abe6a16cb21babb42adfbb14cf85c2e953d20559f898f4a46ec30118d0",
	"autonomous-manual-test/SKILL.md": "287b81386240bcc4edba06ca7a6a9f46155dd5650841eb8f12dc2bf8510021cd",
	"autonomous-recovery/SKILL.md":    "76808c7a2634eb9fad7eaa72b85895f51cbe894c8baf2c4a8f117705c2d89fde",
	"autonomous-task/SKILL.md":        "469eeecf30401e4f837d07aa3e92a1baf7f33597a59ba13ec245ab13c80535fb",
	"autonomous-verify/SKILL.md":      "ab307a8e8e00b3330c524a02746798e463765aab3e9040c1af79452a6b74901d",
	"taskrail-decompose/SKILL.md":     "a144c7bd6e333d1a07b6b991468ce8319869118cea0014e302dc3f81a9f33746",
	"taskrail-gap/SKILL.md":           "e06e81b570cfb00eaf153e6e0d4da39172243d8f77b3b39f9da1963852f719eb",
	"taskrail-import/SKILL.md":        "2ef36eebe7107e7061e6d42bf253ea6a6a652b94c8b451dd3736ab02a9575d50",
	"taskrail-repair/SKILL.md":        "14f3fbe874d6e9bbc8c96ea60e7f596c427dfa422659f418855ff846f5fb84c0",
	"taskrail-retrofit/SKILL.md":      "86bea78a6be520de7d1e71ced8cd8a37fc448eb725665062f00a70d81b53a976",
	"taskrail-spec/SKILL.md":          "a89f655270b030c2b65fbea81d1bbafeb773e6f61b87ce721e8774601eaf1fe0",
}

// skillEdited reports whether an installed copy may hold a local change. It
// does not when it matches v0.4.0 or this binary's package. Two differences are
// no edit: the version stamp, which is "0.0.0-dev" after `go install`, and line
// endings, which Git converts on checkout on Windows. Any other copy counts as
// edited, because this binary cannot tell its text from a local change.
func skillEdited(packagePath string, existing []byte) (bool, error) {
	existing = bytes.ReplaceAll(existing, []byte("\r\n"), []byte("\n"))
	version, err := skillVersionOf(existing)
	if err != nil {
		return false, fmt.Errorf("read installed skill version of %s: %w", packagePath, err)
	}
	released := bytes.Replace(existing, fmt.Appendf(nil, "\n%s: %q\n", legacySkillVersionKey, version),
		fmt.Appendf(nil, "\n%s: %q\n", legacySkillVersionKey, "v0.4.0"), 1)
	if digestBytes(released) == releasedSkillDigests[packagePath] {
		return false, nil
	}
	unedited, err := localSkillStampPackaged(packagePath, version)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(existing, unedited), nil
}

// skillBackupMember saves a skill's replaced bytes as a new timestamped sibling
// of dest. Members otherwise publish in path order, which would replace the
// edited skill before its backup exists.
func (s *Service) skillBackupMember(dest string, content []byte) (durabletx.Member, error) {
	backup, err := s.backupPath(dest)
	if err != nil {
		return durabletx.Member{}, err
	}
	reported := relPath(s.paths.RepoRoot, backup)
	return durabletx.Member{
		Kind: durabletx.Worktree, Reported: reported, Path: reported, Content: content, PreSemantic: true,
	}, nil
}
