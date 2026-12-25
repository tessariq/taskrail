package main

import "testing"

func TestCheckCoverage(t *testing.T) {
	listed := []event{
		{Action: "output", Package: "a", Output: "TestCheckedCombinedReviewPublication\n"},
		{Action: "output", Package: "a", Output: "TestLoopExample\n"},
		{Action: "output", Package: "a", Output: "TestNewCase\n"},
		{Action: "output", Package: "b", Output: "TestNewCase\n"},
	}
	first := event{Action: "pass", Package: "a", Test: "TestNewCase"}
	second := event{Action: "skip", Package: "b", Test: "TestNewCase"}
	child := event{Action: "pass", Package: "a", Test: "TestNewCase/Loop"}
	for _, tc := range []struct {
		name    string
		results []event
		wantErr bool
	}{
		{"complete", []event{second, child, first}, false},
		{"missing", []event{first}, true},
		{"duplicate masks omission", []event{first, first}, true},
		{"wrong group", []event{first, second, {Action: "pass", Package: "a", Test: "TestLoopExample"}}, true},
	} {
		if err := checkCoverage("remaining", listed, tc.results); (err != nil) != tc.wantErr {
			t.Errorf("%s: got %v, want error %v", tc.name, err, tc.wantErr)
		}
	}
}
