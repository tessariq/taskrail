package taskrail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// The expected shapes come from the companion's own text. Decoding into the Go
// structs could not detect a wrong field name: encoding/json matches names
// without regard to case, even with DisallowUnknownFields (T-432).
type contractType []contractAlternative

type contractAlternative struct {
	token  string // scalar, literal, or shape name
	list   contractType
	object []contractField
}

type contractField struct {
	name     string
	optional bool // written as name? in the companion
	typ      contractType
}

var (
	contractShapeStart  = regexp.MustCompile(`(?m)^([A-Z]\w+) (?:\{|= )`)
	contractEmptyMember = regexp.MustCompile("(?m)^\\| `([A-Z]\\w+)\\.([^`]+)` \\|")
	contractToken       = regexp.MustCompile(`[\w./-]+|[{}\[\]:,|?]`)
	contractSHA256      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Fixture tasks are numbered from T-001, Taskrail's own current ones above T-100.
	internalTaskKey = regexp.MustCompile(`\bT-[1-9]\d{2}`)
)

func loopResultShapes(t *testing.T) contractChecker {
	t.Helper()
	return companionShapes(t, "LoopDiagnostic")
}

// companionShapes reads every documented shape. An envelope then accepts only the
// given results, because the companion assigns results to each command.
func companionShapes(t *testing.T, results ...string) contractChecker {
	t.Helper()
	companion := readCompanion(t)
	shapes := contractChecker{}
	for _, match := range contractShapeStart.FindAllStringSubmatchIndex(companion, -1) {
		block, _, _ := strings.Cut(companion[match[1]-1:], "\n\n") // tokenizing the rest each time is slow
		parser := contractParser{tokens: contractToken.FindAllString(block, -1)}
		shapes[companion[match[2]:match[3]]] = parser.parseType()
	}
	// The Warnings section states this union in prose.
	for _, name := range slices.Sorted(maps.Keys(shapes)) {
		if strings.HasSuffix(name, "Warning") {
			shapes["Warning"] = append(shapes["Warning"], contractAlternative{token: name})
		}
	}
	exceptions := contractEmptyMember.FindAllStringSubmatch(companion, -1)
	if len(exceptions) == 0 {
		t.Fatal("the companion has no table of members that may be empty")
	}
	for _, member := range exceptions {
		shapes.allowEmpty(t, member[1], strings.Split(member[2], "."))
	}
	shapes.acceptResults(results...)
	return shapes
}

func (c contractChecker) allowEmpty(t *testing.T, shape string, path []string) {
	t.Helper()
	typ := c[shape]
	for i, name := range path {
		name, isList := strings.CutSuffix(name, "[]")
		at := -1
		if len(typ) != 0 {
			at = slices.IndexFunc(typ[0].object, func(field contractField) bool { return field.name == name })
		}
		if at < 0 {
			t.Fatalf("the companion lists an unknown member %s.%s", shape, strings.Join(path, "."))
		}
		member := &typ[0].object[at].typ
		if isList {
			member = &(*member)[0].list
		}
		if i == len(path)-1 {
			*member = append(*member, contractAlternative{token: `""`})
		}
		typ = *member
	}
}

func (c contractChecker) acceptResults(results ...string) {
	c["CommandResult"] = nil
	for _, result := range results {
		c["CommandResult"] = append(c["CommandResult"], contractAlternative{token: result})
	}
}

type contractParser struct{ tokens []string }

func (p *contractParser) next() string {
	token := p.tokens[0]
	p.tokens = p.tokens[1:]
	return token
}

func (p *contractParser) expect(token string) {
	if got := p.next(); got != token {
		panic(fmt.Sprintf("companion shape has %q, want %q", got, token))
	}
}

func (p *contractParser) parseType() contractType {
	var parsed contractType
	for {
		var alternative contractAlternative
		switch token := p.next(); token {
		case "[":
			alternative.list = contractType{} // stays empty for a list that is always []
			if p.tokens[0] != "]" {
				alternative.list = p.parseType()
			}
			p.expect("]")
		case "{":
			for p.tokens[0] != "}" {
				if p.tokens[0] == "," {
					p.next()
				}
				field := contractField{name: p.next(), optional: p.tokens[0] == "?"}
				if field.optional {
					p.next()
				}
				p.expect(":")
				field.typ = p.parseType()
				alternative.object = append(alternative.object, field)
			}
			p.next()
		default:
			alternative.token = token
		}
		parsed = append(parsed, alternative)
		if len(p.tokens) == 0 || p.tokens[0] != "|" {
			return parsed
		}
		p.next()
	}
}

type contractChecker map[string]contractType

func (c contractChecker) check(path string, typ contractType, raw json.RawMessage) error {
	var failures []error
	for _, alternative := range typ {
		err := c.checkAlternative(path, alternative, raw)
		if err == nil {
			return nil
		}
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func (c contractChecker) checkAlternative(path string, alternative contractAlternative, raw json.RawMessage) error {
	switch {
	case alternative.list != nil:
		return c.checkList(path, alternative.list, raw)
	case alternative.object != nil:
		return c.checkObject(path, alternative.object, raw)
	case c[alternative.token] != nil:
		return c.check(path, c[alternative.token], raw)
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	text, isText := value.(string)
	matches := false
	switch token := alternative.token; {
	case token == "null":
		matches = value == nil
	case token == "boolean":
		_, matches = value.(bool)
	case token == "integer":
		number, ok := value.(json.Number)
		_, err := number.Int64()
		matches = ok && err == nil
	case token == "number":
		_, matches = value.(json.Number)
	case token == "string":
		matches = isText && text != "" && (!strings.Contains(path[strings.LastIndex(path, ".")+1:], "sha256") || contractSHA256.MatchString(text))
	case token == "ErrorCode":
		matches = isText && slices.Contains(MachineErrorCodes(), text)
	case unicode.IsUpper(rune(token[0])):
		return fmt.Errorf("%s: the companion defines no shape %s", path, token)
	default:
		// A literal such as 1 is a JSON value itself; any other is a string.
		matches = string(raw) == token || !json.Valid([]byte(token)) && isText && text == token
	}
	if !matches {
		return fmt.Errorf("%s: %s is not %s", path, raw, alternative.token)
	}
	return nil
}

func (c contractChecker) checkObject(path string, fields []contractField, raw json.RawMessage) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("%s: not an object: %s", path, raw)
	}
	var names, want []string
	var failures []error
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return err
		}
		var member json.RawMessage
		if err := decoder.Decode(&member); err != nil {
			return err
		}
		names = append(names, fmt.Sprint(name))
		if i := slices.IndexFunc(fields, func(field contractField) bool { return field.name == name }); i >= 0 {
			failures = append(failures, c.check(path+"."+fields[i].name, fields[i].typ, member))
		}
	}
	for _, field := range fields {
		if !field.optional || slices.Contains(names, field.name) {
			want = append(want, field.name)
		}
	}
	if !slices.Equal(names, want) {
		failures = append(failures, fmt.Errorf("%s: members are %v, want %v", path, names, want))
	}
	return errors.Join(failures...)
}

func (c contractChecker) checkList(path string, element contractType, raw json.RawMessage) error {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return fmt.Errorf("%s: not a list: %s", path, raw)
	}
	var failures []error
	if len(element) == 0 && len(items) != 0 {
		failures = append(failures, fmt.Errorf("%s: not an empty list: %s", path, raw))
	}
	var previous []string
	for i, item := range items {
		failures = append(failures, c.check(fmt.Sprintf("%s[%d]", path, i), element, item))
		if len(element) != 1 || element[0].token != "Violation" {
			continue
		}
		var violation struct{ Code, Path, Message *string }
		if err := json.Unmarshal(item, &violation); err != nil || violation.Code == nil || violation.Message == nil {
			continue // already reported above
		}
		// The second element ranks a null path after every present path.
		key := []string{*violation.Code, "1", "", *violation.Message}
		if violation.Path != nil {
			key[1], key[2] = "0", *violation.Path
		}
		if i > 0 && slices.Compare(previous, key) > 0 {
			failures = append(failures, fmt.Errorf("%s: violations are not ordered by code, path, message: %s", path, raw))
		}
		previous = key
	}
	return errors.Join(failures...)
}

func checkLoopResultDocument(shapes contractChecker, document []byte) (LoopDiagnostic, error) {
	var envelope struct {
		Result LoopDiagnostic
		Error  *struct {
			Code    string
			Details LoopDiagnostic
		}
	}
	if err := json.Unmarshal(document, &envelope); err != nil {
		return LoopDiagnostic{}, err
	}
	report, shape := envelope.Result, "SuccessEnvelope"
	var failures []error
	if envelope.Error != nil {
		report, shape = envelope.Error.Details, "ErrorEnvelope"
		if !slices.Contains(loopPostflightErrors, envelope.Error.Code) {
			if report.Outcome != "" {
				return report, fmt.Errorf("refusal %s carries a loop diagnostic", envelope.Error.Code)
			}
			return report, shapes.check("$", shapes[shape], document)
		}
		if envelope.Error.Code != report.Outcome {
			failures = append(failures, fmt.Errorf("error code %s differs from outcome %s", envelope.Error.Code, report.Outcome))
		}
	}
	failures = append(failures, shapes.check("$", shapes[shape], document))
	if report.Validation.Valid != (len(report.Validation.Violations) == 0) {
		failures = append(failures, fmt.Errorf("validation does not explain itself: %+v", report.Validation))
	}
	if envelope.Error != nil && !loopFailureExplained(report) {
		failures = append(failures, fmt.Errorf("nothing explains the failure %s", report.Outcome))
	}
	if key := internalTaskKey.Find(document); key != nil {
		failures = append(failures, fmt.Errorf("document names the internal task %s", key))
	}
	return report, errors.Join(failures...)
}

// loopFailureExplained looks for a violation, a nonzero exit code, a signal, or a
// timeout. An outcome alone does not say what went wrong (T-470).
func loopFailureExplained(report LoopDiagnostic) bool {
	ended := func(exitCode *int, signal *string, timedOut bool) bool {
		return exitCode != nil && *exitCode != 0 || signal != nil || timedOut
	}
	child := func(c LoopIterationChild) bool { return ended(c.ExitCode, c.Signal, c.TimedOut) }
	check := func(c LoopCheckEvidence) bool {
		return ended(c.ExitCode, c.Signal, c.TimedOut) || len(c.MutationViolations)+len(c.ProcessViolations) != 0
	}
	if len(report.Validation.Violations)+len(report.MutationViolations)+len(report.ProcessViolations) != 0 {
		return true
	}
	if last := report.LastIteration; last != nil {
		return child(last.Child) || last.Check != nil && check(*last.Check)
	}
	return report.Parallel != nil && slices.ContainsFunc(report.Parallel.Workers, func(worker ParallelWorker) bool {
		return len(worker.Violations) != 0 || child(worker.Child) || worker.Check != nil && check(worker.Check.Evidence)
	})
}

func requireLoopResultContract(t *testing.T, document []byte) LoopDiagnostic {
	t.Helper()
	report, err := checkLoopResultDocument(loopResultShapes(t), document)
	if err != nil {
		t.Fatalf("result file breaks the machine contract:\n%v\n%s", err, document)
	}
	return report
}

// requireLoopReportContract covers reports a test obtains without the CLI.
func requireLoopReportContract(t *testing.T, report LoopDiagnostic) LoopDiagnostic {
	t.Helper()
	var cause error
	if !slices.Contains([]string{"no_work", "iteration_limit", "batch_pass"}, report.Outcome) {
		cause = WithMachineErrorCode(report.Outcome, errors.New("loop stopped"))
	}
	document, err := EncodeLoopResultFileDocument(&report, cause, nil)
	if err != nil {
		t.Fatal(err)
	}
	return requireLoopResultContract(t, document)
}

// matchesGoType compares the members of a documented shape with the Go type that
// encodes it. A pointer may stand for a value the shape requires, because the type
// alone cannot say that it is always set.
func (c contractChecker) matchesGoType(path string, shape contractType, typ reflect.Type) error {
	nullable := slices.ContainsFunc(shape, func(a contractAlternative) bool { return a.token == "null" })
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	} else if nullable {
		return fmt.Errorf("%s: documented as nullable, but %s is not", path, typ)
	}
	first := shape[0]
	if named := c[first.token]; named != nil {
		return c.matchesGoType(path, named, typ)
	}
	switch typ.Kind() {
	case reflect.Struct:
		var names []string
		var failures []error
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || name == "-" {
				continue
			}
			names = append(names, name)
			if at := slices.IndexFunc(first.object, func(f contractField) bool { return f.name == name }); at >= 0 {
				failures = append(failures, c.matchesGoType(path+"."+name, first.object[at].typ, field.Type))
			}
		}
		var want []string
		for _, field := range first.object {
			want = append(want, field.name)
		}
		if !slices.Equal(names, want) {
			failures = append(failures, fmt.Errorf("%s: Go members are %v, documented are %v", path, names, want))
		}
		return errors.Join(failures...)
	case reflect.Slice:
		if len(first.list) != 0 {
			return c.matchesGoType(path+"[]", first.list, typ.Elem())
		}
	}
	documented := reflect.String
	switch {
	case first.list != nil:
		documented = reflect.Slice
	case first.object != nil:
		documented = reflect.Struct
	case first.token == "boolean":
		documented = reflect.Bool
	case first.token == "integer" || json.Valid([]byte(first.token)):
		documented = reflect.Int
	}
	if kind := typ.Kind(); kind != documented && (kind != reflect.Int64 || documented != reflect.Int) {
		return fmt.Errorf("%s: Go type %s does not encode the documented %+v", path, typ, shape)
	}
	return nil
}

// This runs in the documentation lane, where the tests that check real result
// files are too slow (T-470).
func TestLoopResultShapesMatchGoTypes(t *testing.T) {
	shapes := loopResultShapes(t)
	if err := shapes.matchesGoType("LoopDiagnostic", shapes["LoopDiagnostic"], reflect.TypeFor[LoopDiagnostic]()); err != nil {
		t.Fatal(err)
	}
}

// The checker must catch what a case-insensitive struct decode accepts.
func TestLoopResultContractRejectsDeviations(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)
	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := EncodeLoopResultFileDocument(&report, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, encoded); err != nil {
		t.Fatal(err)
	}
	document, shapes := compact.String(), loopResultShapes(t)
	if _, err := checkLoopResultDocument(shapes, []byte(document)); err != nil {
		t.Fatalf("unchanged document: %v", err)
	}
	for name, change := range map[string][2]string{
		"wrong case":     {`"mode":`, `"Mode":`},
		"missing":        {`"remote":"not_checked",`, ``},
		"unknown":        {`"remote":`, `"extra":1,"remote":`},
		"reordered":      {`"schema_version":1,"command":"loop"`, `"command":"loop","schema_version":1`},
		"quoted number":  {`"schema_version":1`, `"schema_version":"1"`},
		"null list":      {`"commits":[]`, `"commits":null`},
		"unlisted value": {`"mode":"committed"`, `"mode":"Committed"`},
		"empty string":   {`"root":"."`, `"root":""`},
	} {
		changed := strings.Replace(document, change[0], change[1], 1)
		if _, err := checkLoopResultDocument(shapes, []byte(changed)); changed == document || err == nil {
			t.Errorf("%s: changed = %t, error = %v; want a rejected change", name, changed != document, err)
		}
	}
}

func TestLoopResultFileMatchesContract(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	binary := buildTaskrailExecutable(t)
	check := buildLoopCheck(t)
	helper := func(mode, argument string) []string {
		return []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", mode, argument}
	}
	record := filepath.Join(t.TempDir(), "record")
	// The helper child recognizes an integration prompt by this opening.
	template := "Use this coordinator-owned parallel integration prompt instead.\n"
	for _, tc := range []struct {
		name, outcome, checkMode string
		tasks, iterations        int // iterations counts the children the scenario starts for tasks
		flags, child             []string
		replacePrompt            string
		verify                   func(LoopDiagnostic) bool
	}{
		{name: "no work", outcome: "no_work", child: []string{"not-run"},
			verify: func(r LoopDiagnostic) bool { return r.LastIteration == nil && r.Validation.Valid }},
		{name: "refused prompt", tasks: 1, flags: []string{"--allow-prompt-override-sha256", strings.Repeat("0", 64)}, child: []string{"not-run"},
			verify: func(r LoopDiagnostic) bool { return r.LastIteration == nil }},
		{name: "missing child", outcome: "child_failed", tasks: 1, child: []string{"./missing-child"},
			verify: func(r LoopDiagnostic) bool {
				return r.LastIteration.Child == LoopIterationChild{} && hasLoopIntegrityCode(r.ProcessViolations, "launch_failed")
			}},
		{name: "sequential success", outcome: "iteration_limit", checkMode: "pass", tasks: 2, iterations: 1, flags: []string{"--timeout", "1m"}, child: helper("parallel-worker", "unused"),
			verify: func(r LoopDiagnostic) bool { return r.RemainingTask != nil && r.LastIteration.Check != nil }},
		{name: "child failure", outcome: "child_failed", tasks: 1, iterations: 1, child: helper("nonzero", record), replacePrompt: "task-implementation",
			verify: func(r LoopDiagnostic) bool {
				return r.Validation.Valid && r.LastIteration.Prompt.Source == "replacement" && r.LastIteration.Prompt.OverrideAuthorized &&
					len(r.MutationViolations)+len(r.ProcessViolations) == 0 // the exit code says enough
			}},
		{name: "mutation in valid repository", outcome: "invalid_postflight", tasks: 1, iterations: 1, child: helper("mutate-git-config", record),
			verify: func(r LoopDiagnostic) bool {
				return r.Validation.Valid && hasLoopIntegrityCode(r.MutationViolations, "git_config_changed") && hasLoopIntegrityCode(r.MutationViolations, "integrity_violation")
			}},
		{name: "invalid repository", outcome: "invalid_postflight", tasks: 1, iterations: 1, child: []string{"git", "rm", "--quiet", "planning/STATE.md"},
			verify: func(r LoopDiagnostic) bool { return !r.Validation.Valid }},
		{name: "unreadable HEAD", outcome: "invalid_postflight", tasks: 1, iterations: 1, child: []string{"git", "update-ref", "-d", "HEAD"},
			verify: func(r LoopDiagnostic) bool {
				return r.Validation.Valid && !r.Git.Clean && !r.Git.Descendant && hasLoopIntegrityCode(r.MutationViolations, "postflight_evidence_missing")
			}},
		{name: "parallel success", outcome: "batch_pass", checkMode: "pass", tasks: 2, iterations: 2, flags: []string{"--max-iterations", "3", "--parallel", "3"}, child: helper("parallel-worker", "unused"),
			// Workers clear the authorization for their built-in prompt. Clearing only
			// the digest would make them refuse it as empty (T-479).
			replacePrompt: "loop-integration",
			verify: func(r LoopDiagnostic) bool {
				children := r.Parallel.Integration.Children
				return len(children) == 1 && children[0].Prompt.Source == "replacement"
			}},
		{name: "parallel missing child", outcome: "batch_failed", checkMode: "pass", tasks: 2, flags: []string{"--max-iterations", "2", "--parallel", "2"}, child: []string{"./missing-child"},
			// A worker that got another prompt than the source would not try to launch.
			replacePrompt: "task-implementation",
			verify: func(r LoopDiagnostic) bool {
				return hasLoopIntegrityCode(r.Parallel.Workers[0].Violations, "launch_failed") && hasLoopIntegrityCode(r.Parallel.Workers[1].Violations, "launch_failed")
			}},
		{name: "parallel failed candidate", outcome: "batch_partial", checkMode: "build", tasks: 3, iterations: 3, flags: []string{"--max-iterations", "3", "--parallel", "3"}, child: helper("parallel-conflict-worker", "semantic"),
			verify: func(r LoopDiagnostic) bool {
				return len(r.Parallel.Workers[1].Violations) != 0 && r.Parallel.Workers[1].Check != nil
			}},
		{name: "parallel child breaks source", outcome: "batch_failed", checkMode: "pass", tasks: 2, iterations: 2, flags: []string{"--max-iterations", "2", "--parallel", "2"}, child: []string{"git", "-C", "SOURCE", "rm", "-r", "--quiet", "planning/tasks"},
			// Validation alone takes a missing tasks directory for an empty ledger (T-441).
			verify: func(r LoopDiagnostic) bool {
				return !r.Validation.Valid && r.RemainingTask == nil && !r.Git.Clean && r.Git.Descendant && len(r.MutationViolations) == 1 && r.MutationViolations[0].Code == "source_drift"
			}},
		// Git refuses to read a worktree whose repository claims to be bare.
		{name: "parallel child makes source unreadable", outcome: "batch_failed", checkMode: "pass", tasks: 2, iterations: 2, flags: []string{"--max-iterations", "2", "--parallel", "2"}, child: []string{"git", "-C", "SOURCE", "config", "core.bare", "true"},
			verify: func(r LoopDiagnostic) bool {
				return !r.Git.Clean && !r.Git.Descendant && hasLoopIntegrityCode(r.MutationViolations, "postflight_evidence_missing")
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := loopFixture(t)
			if i := slices.Index(tc.child, "SOURCE"); i >= 0 {
				tc.child[i] = repo
			}
			writeFile(t, filepath.Join(repo, "go.mod"), "module example.com/contractfixture\n\ngo 1.26\n")
			writeFile(t, filepath.Join(repo, "api.go"), "package fixture\nfunc Old() {}\n")
			writeFile(t, filepath.Join(repo, ".gitattributes"), "* text eol=lf\n")
			for i := range tc.tasks {
				id := fmt.Sprintf("T-%03d-ready", i+1)
				writeTask(t, repo, id, id, "todo", "high", "specs/v0.1.0.md#summary", nil)
				setLoopPolicy(t, repo, id, "allow", "independent work")
			}
			destination := filepath.Join(t.TempDir(), "result.json")
			args := append([]string{"loop", "--result-file", destination}, tc.flags...)
			if tc.replacePrompt != "" {
				writeFile(t, filepath.Join(repo, ".taskrail", "prompts", "v1", tc.replacePrompt+".md"), template)
				args = append(args, "--allow-prompt-override-sha256", promptDigest([]byte(template)))
			}
			if tc.checkMode != "" {
				t.Setenv("LOOP_CHECK_MODE", tc.checkMode)
				t.Setenv("LOOP_CHECK_RECORD", filepath.Join(t.TempDir(), "checks"))
				args = append(args, "--check", check)
			}
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "prepare loop")
			command := exec.CommandContext(context.Background(), binary, append(append(args, "--"), tc.child...)...)
			command.Dir = repo
			output, _ := command.CombinedOutput()
			document, err := os.ReadFile(destination)
			if err != nil {
				t.Fatalf("read result file: %v\n%s", err, output)
			}
			report := requireLoopResultContract(t, document)
			if report.Outcome != tc.outcome || report.IterationsCompleted != tc.iterations || !tc.verify(report) {
				t.Fatalf("unexpected report, want %s after %d iterations:\n%s", tc.outcome, tc.iterations, document)
			}
		})
	}
}
