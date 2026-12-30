package taskrail

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Taskrail is an ordinary word in a commit message, so only a statement or trailer
// about who made the commit counts as credit. Credit to another tool is the choice
// of the user, whose repository may ask for it (T-632).
const (
	loopMadeVerb    = `(?:co-?)?(?:assisted|authored|built|coded|committed|completed|created|developed|drafted|generated|implemented|made|prepared|produced|written)`
	loopMadeSubject = `(?:(?:these|this)\s+(?:changes?|code|commits?|feature|fix|implementation|patch|pr|pull\s+request|work)|the\s+(?:changes?|commits?|implementation|patch))\s+(?:was|were|is|are|has\s+been|have\s+been)\s+`
	loopTaskrail    = `(?:(?:the|an?|my|our)[ ]+)?taskrail(?:[ -]+(?:agent|ai|assistant|bot|cli|loop|v?\d[\w.-]*\b))*`
)

var (
	// "Tested-with: Taskrail 0.5" names what was tested, not who tested it.
	loopCreditTrailer   = regexp.MustCompile(`(?im)^[ \t]*((?:(?:ai-)?` + loopMadeVerb + `-(?:by|with|using)|(?:reviewed|signed-off|tested|verified)-by)[ \t]*:[ \t]*(?:\r?\n[ \t]+)*(\S.*))$`)
	loopTaskrailTrailer = regexp.MustCompile(`(?im)^[ \t]*((?:taskrail-[\w-]+[ \t]*:|(?:(?:(?:ai|coding)-)?agent|via)[ \t]*:[ \t]*(?:.*(?:\b(?:and|the|via)[ ]+|[(,&+][ ]*))?[\[*_\x60]*taskrail\b).*)$`)
	// Another tool may come first, as in "Generated with Claude Code via Taskrail". Its
	// capital tells it from "created by hand or via Taskrail".
	loopTaskrailPhrase = regexp.MustCompile(`(?i)\b((?:` + loopMadeSubject + `)?(?:(?:automatically|entirely|fully|largely|mostly|partially|partly)\s+)?` +
		loopMadeVerb + `\s+(?:(?:with|using)\s+(?:the\s+)?(?:assistance|help)\s+(?:from|of)|by|using|via|with)\s+` +
		`(?:(?-i:[\[*_]*\p{Lu})\S*[ ]+(?:\S+[ ]+){0,2}\(?(?:and|via)[ ]+)?[\[*_\x60]*` + loopTaskrail + `)[\]*_\x60]*[ \t]*(?:$|[\r\n(<)]|[.,;:!?](?:\s|$))`)

	// Ai is a given name.
	loopAgentName = regexp.MustCompile(`(?:^|[^\pL\pN])(?:AI|(?i:agent|aider|amp|chatgpt|claude|cline|codex|copilot|cursor|devin|gemini|gpt|jules|junie|kiro|opencode|openhands|windsurf))(?:$|[^\pL])`)
)

// loopGitIdentities reads whom Git would name as author and committer, from
// configuration and environment alike. Git fails if it knows nobody.
func loopGitIdentities(root string) []string {
	var identities []string
	for _, variable := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		output, err := gitCommand(root, "var", variable)
		if end := strings.LastIndex(output, ">"); err == nil && end >= 0 {
			identities = append(identities, output[:end+1])
		}
	}
	return identities
}

// loopDeliveryMetadataLeak says what in a commit's message or identity exposes
// the local plan, credits Taskrail, or was invented. It is empty for a clean commit.
func loopDeliveryMetadataLeak(commit string, evidence loopDeliveryEvidence) (string, error) {
	// Git log would convert the identity between encodings, but git var does not.
	output, err := gitCommand(evidence.Root, "cat-file", "commit", commit)
	if err != nil {
		return "", err
	}
	header, message, ok := strings.Cut(output, "\n\n")
	if !ok {
		return "", errors.New("Git returned a malformed commit")
	}
	private, configured := loopPrivateTerms(evidence), evidence.Preflight.identities
	at, found := findLoopTerm(message, private)
	if found == "" {
		at, found = findTaskrailCredit(message, configured)
	}
	if found != "" {
		return fmt.Sprintf("line %d of the commit message has %.200q", 1+strings.Count(message[:at], "\n"), found), nil
	}
	for _, line := range strings.Split(header, "\n") {
		role, identity, _ := strings.Cut(line, " ")
		if role != "author" && role != "committer" {
			continue
		}
		identity = identity[:strings.LastIndex(identity, ">")+1] // the date follows
		if slices.Contains(configured, identity) {
			continue
		}
		if _, found := findLoopTerm(identity, private); found != "" || inventedLoopIdentity(identity) {
			return fmt.Sprintf("the %s is %.200q, which is not the Git identity from before the run", role, identity), nil
		}
	}
	return "", nil
}

type loopPrivateTerm struct {
	text          string
	before, after string // what may surround text, as regular expressions
}

// loopPrivateTerms lists the selected task and the managed paths, both where
// they are stored and under their logical names. Those cannot be product files
// too, because Taskrail refuses a local plan beside a committed one.
func loopPrivateTerms(evidence loopDeliveryEvidence) []loopPrivateTerm {
	const wordStart, pathStart, wordEnd = `(?:^|[^\pL\pN-])`, `(?:^|[^\pL\pN_./-])(?:\./)?`, `(?:$|[^\pL\pN])`
	storageRoot := evidence.Preflight.Storage().Root
	key, _ := taskIDPrefix(evidence.SelectedTask)
	terms := []loopPrivateTerm{{text: storageRoot}, {key, wordStart, wordEnd}}
	if evidence.SelectedTask != key {
		terms = append(terms, loopPrivateTerm{text: evidence.SelectedTask})
	}
	for _, inputs := range []map[string][]byte{evidence.Preflight.Inputs(), evidence.PostflightInputs} {
		for name := range inputs {
			if logical, ok := strings.CutPrefix(name, storageRoot+"/"); ok {
				name = logical
				if strings.HasPrefix(name, "prompts/") {
					name = path.Join(taskrailConfigDir, name)
				}
			}
			terms = append(terms, loopPrivateTerm{name, pathStart, wordEnd})
		}
	}
	slices.SortFunc(terms, func(a, b loopPrivateTerm) int { return strings.Compare(b.text, a.text) }) // T-001-slug before T-001
	return slices.Compact(terms)
}

func findLoopTerm(text string, terms []loopPrivateTerm) (int, string) {
	slashed := strings.ReplaceAll(text, `\`, "/")
	lower := strings.ToLower(slashed)
	for _, term := range terms {
		if term.text == "" || !strings.Contains(lower, strings.ToLower(term.text)) {
			continue
		}
		// A file name need not be valid UTF-8, but a pattern must be.
		pattern := regexp.MustCompile(`(?i)` + term.before + `(` + regexp.QuoteMeta(strings.ToValidUTF8(term.text, "\uFFFD")) + `)` + term.after)
		if found := pattern.FindStringSubmatchIndex(slashed); found != nil {
			return found[2], text[found[2]:found[3]]
		}
	}
	return 0, ""
}

func findTaskrailCredit(message string, configured []string) (int, string) {
	for _, found := range loopCreditTrailer.FindAllStringSubmatchIndex(message, -1) {
		credited := strings.TrimSpace(message[found[4]:found[5]])
		if !slices.Contains(configured, credited) && namesTaskrail(credited) {
			return found[2], strings.TrimSpace(message[found[2]:found[3]])
		}
	}
	// A subject such as "taskrail-loop: renew the lock" names a component.
	if subject := strings.Index(message, "\n"); subject >= 0 {
		if found := loopTaskrailTrailer.FindStringSubmatchIndex(message[subject:]); found != nil {
			return subject + found[2], strings.TrimSpace(message[subject+found[2] : subject+found[3]])
		}
	}
	for _, found := range loopTaskrailPhrase.FindAllStringSubmatchIndex(message, -1) {
		if startsLoopStatement(message, found[2]) {
			return found[2], message[found[2]:found[3]]
		}
	}
	return 0, ""
}

// startsLoopStatement tells "Generated by Taskrail." from prose that ends alike,
// such as "the lock is created by Taskrail.", also where prose wraps or lists
// "- written by Taskrail" among other cases.
func startsLoopStatement(message string, at int) bool {
	before := strings.TrimRightFunc(message[:at], func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".:;!?([", r)
	})
	if before == "" {
		return true
	}
	gap := message[len(before):at]
	line := strings.LastIndex(gap, "\n")
	if unicode.IsUpper(rune(message[at])) || !strings.Contains(message[:at], "\n") {
		return line >= 0 || strings.ContainsAny(before[len(before)-1:], ".:;!?([") || strings.Contains(gap, " -") || strings.ContainsAny(gap, "–—")
	}
	// In the body, a phrase in lower case must also have a line of its own.
	if line < 0 {
		return false
	}
	if mark := strings.Fields(gap[line:]); len(mark) != 0 {
		return !slices.Contains([]string{"-", "*", "+", "•"}, mark[0])
	}
	return strings.Count(gap, "\n") > 1
}

func namesTaskrail(text string) bool {
	return strings.Contains(strings.ToLower(text), "taskrail")
}

// inventedLoopIdentity reports whether "Name <address>" names Taskrail or an
// agent. The domain is not searched for agents, because a company can have one.
func inventedLoopIdentity(identity string) bool {
	person := identity
	if domain := strings.LastIndex(identity, "@"); domain >= 0 {
		person = identity[:domain]
	}
	return namesTaskrail(identity) || loopAgentName.MatchString(person)
}
