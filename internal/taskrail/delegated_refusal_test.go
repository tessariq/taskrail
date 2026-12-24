package taskrail

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// T-460: an operator who clears a dead coordinator's lock must not hand its
// orphaned child the writers that take the lock themselves. No lock is held
// here, so only the delegated environment can cause the refusal. Each preview
// runs under the same environment and must keep working.
func TestDirectLockWritersRefuseDelegatedEnvironmentWithoutLock(t *testing.T) {
	now := time.Date(2026, 8, 17, 9, 0, 0, 0, time.UTC)
	localRepo := func(in InitInput) func(*testing.T) (*Service, string) {
		return func(t *testing.T) (*Service, string) {
			if in.WithSkills {
				skipDurableSkillPublication(t)
			}
			repo := t.TempDir()
			initLocalGitRepo(t, repo)
			requireRecoveryDirectoryDurability(t, repo)
			if in.Local {
				if _, err := newTestService(t, repo, now).Init(in); err != nil {
					t.Fatalf("init local: %v", err)
				}
			}
			return newTestService(t, repo, now), repo
		}
	}
	runInit := func(in InitInput) func(*Service) error {
		return func(s *Service) error { _, err := s.Init(in); return err }
	}
	promote := func(in LocalPromoteInput) func(*Service) error {
		return func(s *Service) error { _, err := s.LocalPromote(in); return err }
	}
	localSkills := InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.8"}

	for _, tc := range []struct {
		name    string
		setup   func(*testing.T) (*Service, string)
		apply   func(*Service) error
		preview func(*Service) error
	}{
		{
			name: "init",
			setup: func(t *testing.T) (*Service, string) {
				repo := initGitRepo(t)
				return newTestService(t, repo, now), repo
			},
			apply: runInit(InitInput{}),
		},
		{
			name: "init layout migration",
			setup: func(t *testing.T) (*Service, string) {
				repo := seedLayout1Repo(t)
				return layout1Service(t, repo), repo
			},
			apply:   runInit(InitInput{Apply: true, ConfirmQuiescent: true, DropContinuationNotes: true}),
			preview: runInit(InitInput{}),
		},
		{name: "init local", setup: localRepo(InitInput{}), apply: runInit(InitInput{Local: true})},
		{
			name: "init local skill refresh", setup: localRepo(localSkills),
			apply: runInit(InitInput{WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.9"}),
		},
		{
			name: "retrofit",
			setup: func(t *testing.T) (*Service, string) {
				repo, _ := seedRetrofitRepo(t)
				return newTestService(t, repo, now), repo
			},
			apply:   func(s *Service) error { _, err := s.Retrofit(RetrofitInput{Apply: true}); return err },
			preview: func(s *Service) error { _, err := s.Retrofit(RetrofitInput{}); return err },
		},
		{
			name: "import apply",
			setup: func(t *testing.T) (*Service, string) {
				svc, repo := taskMutationFixture(t)
				writeFile(t, filepath.Join(repo, "draft.json"), `{"schema_version": 1, "target": "tasks", "source": "notes.md",
  "tasks": [{"key": "alpha", "title": "Alpha task", "spec_ref": "specs/v0.1.0.md#summary", "priority": "medium"}]}`)
				return svc, repo
			},
			apply: func(s *Service) error {
				_, err := s.ApplyImportDraft(ApplyDraftInput{DraftPath: "draft.json"})
				return err
			},
		},
		{
			// A takeover replaces an observed lock instead of taking a free one.
			name: "recover takeover", setup: taskMutationFixture,
			apply: func(s *Service) error {
				_, err := s.RecoverTransaction(context.Background(), strings.Repeat("b", 32), true,
					RecoverRequest{TakeOverLockID: strings.Repeat("c", 32), ExpectSHA256: strings.Repeat("d", 64)})
				return err
			},
		},
		{
			name: "task release preview", setup: taskMutationFixture,
			apply: func(s *Service) error {
				_, err := s.ReleaseTask(ReleaseTaskInput{TaskID: "T-002", Reason: "stop", DryRun: true})
				return err
			},
		},
		{
			name: "local promote", setup: localRepo(InitInput{Local: true}),
			apply: promote(LocalPromoteInput{Apply: true}), preview: promote(LocalPromoteInput{}),
		},
		{
			name: "local promote pending skills",
			setup: func(t *testing.T) (*Service, string) {
				svc, repo := localRepo(localSkills)(t)
				if _, err := svc.LocalPromote(LocalPromoteInput{Apply: true}); err != nil {
					t.Fatalf("semantic promotion: %v", err)
				}
				return newTestService(t, repo, now), repo
			},
			apply:   promote(LocalPromoteInput{Apply: true, WithSkills: true}),
			preview: promote(LocalPromoteInput{WithSkills: true}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := tc.setup(t)
			before, lockBefore := snapshotTree(t, repo), snapshotLockFile(t, svc)
			t.Setenv("TASKRAIL_DELEGATION_ID", strings.Repeat("a", 32))
			t.Setenv("TASKRAIL_DELEGATION_TOKEN", "orphan-token")

			if tc.preview != nil {
				if err := tc.preview(svc); err != nil {
					t.Fatalf("delegated preview: %v", err)
				}
			}
			if err := tc.apply(svc); err == nil || MachineFailureFor(err).Code != MachineCodeDelegatedRefused {
				t.Fatalf("delegated apply = %v, want delegated_write_refused", err)
			}
			if got := snapshotTree(t, repo); !mapEqual(got, before) || snapshotLockFile(t, svc) != lockBefore {
				t.Fatal("delegated invocation changed repository bytes")
			}
		})
	}
}

// One leftover or empty variable is enough: a damaged delegated environment
// must never pass for a direct operator. TASKRAIL alone is an operator's own
// binary override.
func TestDelegatedInvocationDetectsPartialEnvironment(t *testing.T) {
	if DelegatedInvocation() {
		t.Fatal("test process already carries a delegated environment")
	}
	for name, want := range map[string]bool{
		"TASKRAIL":                   false,
		"TASKRAIL_EXECUTABLE_SHA256": true,
		"TASKRAIL_DELEGATION_ID":     true,
		"TASKRAIL_DELEGATION_TOKEN":  true,
		"TASKRAIL_FOLLOWUP_MAX":      true,
		"TASKRAIL_FOLLOWUP_WIDTH":    true,
		"TASKRAIL_FOLLOWUP_RANK":     true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			if got := DelegatedInvocation(); got != want {
				t.Fatalf("DelegatedInvocation with only %s = %t, want %t", name, got, want)
			}
		})
	}
}
