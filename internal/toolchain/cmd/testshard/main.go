// Command testshard runs one Windows CI group and checks its results against
// the native test inventory. Group by top-level test so subtests stay together.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const (
	review = "^TestCheckedCombinedReviewPublication$"
	loops  = "Loop|Parallel|SkillEval"
)

type event struct {
	Package, Action, Test, Output string
	Elapsed                       float64
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: testshard review|loops|remaining")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(group string) error {
	filters := map[string][]string{
		"review":    {"-run", review},
		"loops":     {"-run", loops},
		"remaining": {"-skip", review + "|" + loops},
	}
	filter, ok := filters[group]
	if !ok {
		return fmt.Errorf("unknown test group %q", group)
	}
	listed, err := goTest("-list", "^(Test|Example|Fuzz)")
	if err != nil {
		return err
	}
	results, err := goTest(filter...)
	if err != nil {
		return err
	}
	return checkCoverage(group, listed, results)
}

func goTest(filter ...string) ([]event, error) {
	args := append([]string{"test", "-count=1", "-timeout", "60m", "-json"}, filter...)
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Stderr = os.Stderr
	fmt.Println(cmd.String())
	output, err := cmd.Output()
	if err != nil {
		fmt.Print(string(output))
		return nil, err
	}
	var events []event
	decoder := json.NewDecoder(bytes.NewReader(output))
	for decoder.More() {
		var e event
		if err := decoder.Decode(&e); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func checkCoverage(group string, listed, results []event) error {
	testName := regexp.MustCompile(`^(Test|Example|Fuzz)\S*$`)
	isReview, isLoop := regexp.MustCompile(review), regexp.MustCompile(loops)
	want := make(map[string]bool)
	for _, e := range listed {
		name := strings.TrimSpace(e.Output)
		if e.Action != "output" || !testName.MatchString(name) {
			continue
		}
		owner := "remaining"
		switch {
		case isReview.MatchString(name):
			owner = "review"
		case isLoop.MatchString(name):
			owner = "loops"
		}
		if owner == group {
			want[e.Package+"/"+name] = true
		}
	}
	count := len(want)
	if count == 0 {
		return fmt.Errorf("empty test group %q", group)
	}
	for _, e := range results {
		if e.Test == "" || (e.Action != "pass" && e.Action != "skip") {
			continue
		}
		key := e.Package + "/" + e.Test
		fmt.Printf("%s %.3fs %s\n", e.Action, e.Elapsed, key)
		if strings.Contains(e.Test, "/") {
			continue
		}
		if !want[key] {
			return fmt.Errorf("unexpected or duplicate result: %s", key)
		}
		delete(want, key)
	}
	for key := range want {
		return fmt.Errorf("missing %d results, including %s", len(want), key)
	}
	fmt.Printf("%s: verified %d top-level tests\n", group, count)
	return nil
}
