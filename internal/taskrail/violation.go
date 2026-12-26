package taskrail

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Violation codes reuse the registered error code that names the same finding.
// These name the findings with a remedy of their own that no error code covers.
// docs/commands.md lists what a consumer does about each code.
const (
	violationTaskUnreadable       = "task_unreadable"
	violationTaskIDConflict       = "task_id_conflict"
	violationSpecRefInvalid       = "spec_ref_invalid"
	violationStateDrift           = "state_drift"
	violationArtifactReference    = "artifact_reference"
	violationVerificationEvidence = "verification_evidence_invalid"
)

// Violations keeps the order in which the rules found them, which text output
// and failure messages use. JSON gets the contract's order instead.
type Violations []MachineViolation

func (v Violations) MarshalJSON() ([]byte, error) {
	return json.Marshal(encodeMachineViolations(v))
}

func (v Violations) Messages() []string {
	messages := make([]string, len(v))
	for i, violation := range v {
		messages[i] = violation.Message
	}
	return messages
}

func newViolation(code, path, format string, args ...any) MachineViolation {
	violation := MachineViolation{Code: code, Message: fmt.Sprintf(format, args...)}
	// JSON would turn a name that is not UTF-8 into the name of another file.
	if path != "" && utf8.ValidString(path) {
		violation.Path = &path
	}
	return violation
}

// violationsAt gives every message the same code and path.
func violationsAt(code, path string, messages []string) Violations {
	violations := make(Violations, 0, len(messages))
	for _, message := range messages {
		violations = append(violations, newViolation(code, path, "%s", message))
	}
	return violations
}

// errorViolation reports a failure to read the repository as a violation of it.
func errorViolation(err error) MachineViolation {
	failure := MachineFailureFor(err)
	where := ""
	if len(failure.Paths) == 1 {
		where = failure.Paths[0]
	}
	return newViolation(failure.Code, where, "%v", err)
}

// invalidCandidate refuses a write because of what validation found, and puts the
// findings into the error details.
func invalidCandidate(code, subject string, validation ValidationResult) error {
	return WithMachineFailure(MachineFailure{Code: code, Violations: validation.Violations},
		fmt.Errorf("%s: %s", subject, strings.Join(validation.Violations.Messages(), "; ")))
}

// NullableString is null in JSON when it is empty.
type NullableString string

func (s NullableString) MarshalJSON() ([]byte, error) {
	if s == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(s))
}

// nullablePriority is null in JSON unless it is a documented priority. An invalid
// repository can hold any text, which `validate` reports.
type nullablePriority string

func (p nullablePriority) MarshalJSON() ([]byte, error) {
	if _, ok := validPriorites[string(p)]; !ok {
		return []byte("null"), nil
	}
	return json.Marshal(string(p))
}
