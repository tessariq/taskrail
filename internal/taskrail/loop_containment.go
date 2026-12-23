package taskrail

import (
	"os/exec"
	"time"
)

// loopChildTerminationGrace is the specified limit for each containment wait and
// for pipes still held after the deadline or an interrupt.
var loopChildTerminationGrace = 10 * time.Second

// loopChildFinalDrain is the least time streams get to end after cleanup.
const loopChildFinalDrain = 250 * time.Millisecond

// loopChildContainmentEvidence records only processes the platform can observe.
// A child that deliberately escapes its process group is outside this boundary.
type loopChildContainmentEvidence struct {
	Platform              string
	ProcessGroup          int
	NormalDrain           bool
	TerminationRequested  bool
	ForcedTermination     bool
	Survivors             bool
	SurvivorPIDs          []int
	InspectionError       string
	ObservationLimitation string
	leaderReaped          bool
	leaderExitCode        int
	leaderSignal          string
}

type loopChildContainment interface {
	configure(*exec.Cmd)
	verify(pid int) (loopChildContainmentEvidence, error)
	exited(pid int) (bool, int, string, error)
	signal(error) string
	cleanup() (loopChildContainmentEvidence, error)
}
