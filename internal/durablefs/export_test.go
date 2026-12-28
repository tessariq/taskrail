package durablefs

import (
	"errors"
	"os"
)

// RequireDirectoryPublication is requireDirectoryPublication for the external tests.
var RequireDirectoryPublication = requireDirectoryPublication

// OnStagedFile calls step while a temporary file exists: before it is finished,
// before it is published, and after the link that publishes it.
func OnStagedFile(step func()) {
	testHookBarrier = func(barrier Barrier) error {
		if barrier == BarrierContent {
			step()
		}
		return nil
	}
	testHookBeforeStageCAS = func(*os.Root, string) { step() }
	testHookRemoveStage = func(parent *os.Root, name string) error { step(); return parent.Remove(name) }
}

// FailStageRemoval refuses the removal of the nth temporary file.
func FailStageRemoval(n int) {
	testHookRemoveStage = func(parent *os.Root, name string) error {
		if n--; n == 0 {
			return errors.New("injected removal failure")
		}
		return parent.Remove(name)
	}
}

func ResetStageHooks() { testHookBarrier, testHookBeforeStageCAS, testHookRemoveStage = nil, nil, nil }
