package taskrail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	name string
	typ  contractType
}

var (
	contractShapeStart = regexp.MustCompile(`(?m)^([A-Z]\w+) \{`)
	contractToken      = regexp.MustCompile(`[\w./-]+|[{}\[\]:,|]`)
	contractSHA256     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Fixture tasks are numbered from T-001, Taskrail's own current ones above T-100.
	internalTaskKey = regexp.MustCompile(`\bT-[1-9]\d{2}`)
)

func loopResultShapes(t *testing.T) map[string]contractType {
	t.Helper()
	companion := readCompanion(t)
	shapes := map[string]contractType{}
	for _, match := range contractShapeStart.FindAllStringSubmatchIndex(companion, -1) {
		parser := contractParser{tokens: contractToken.FindAllString(companion[match[1]-1:], -1)}
		shapes[companion[match[2]:match[3]]] = parser.parseType()
	}
	shapes["CommandResult"] = contractType{{token: "LoopDiagnostic"}}
	return shapes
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
				name := p.next()
				p.expect(":")
				alternative.object = append(alternative.object, contractField{name, p.parseType()})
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
	case token == "string":
		matches = isText && text != "" && (!strings.HasSuffix(path, "sha256") || contractSHA256.MatchString(text))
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
		want = append(want, field.name)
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
	if key := internalTaskKey.Find(document); key != nil {
		failures = append(failures, fmt.Errorf("document names the internal task %s", key))
	}
	return report, errors.Join(failures...)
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
				return r.Validation.Valid && r.LastIteration.Prompt.Source == "replacement" && r.LastIteration.Prompt.OverrideAuthorized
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
		{name: "parallel child breaks source", outcome: "batch_failed", checkMode: "pass", tasks: 2, iterations: 2, flags: []string{"--max-iterations", "2", "--parallel", "2"}, child: []string{"git", "-C", "SOURCE", "rm", "--quiet", "planning/STATE.md"},
			verify: func(r LoopDiagnostic) bool { return !r.Validation.Valid }},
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
