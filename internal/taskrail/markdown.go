package taskrail

import (
	"fmt"
	"strings"
)

// markdownLinesWithoutFencedContent preserves line indexes and opening fence
// delimiters while blanking fenced content, so scanners share one fence policy
// without allowing code blocks to bridge structural boundaries.
func markdownLinesWithoutFencedContent(markdown string) []string {
	lines, _ := scanMarkdownFences(markdown)
	return lines
}

// scanMarkdownFences also returns the 1-based line of a fence that is still open
// at the end, or 0, so a refusal judges fences exactly as the readers do (T-633).
func scanMarkdownFences(markdown string) (lines []string, openLine int) {
	lines = strings.Split(markdown, "\n")
	var openFence string
	for i, line := range lines {
		fence, rest := markdownFence(line)
		if openFence != "" {
			lines[i] = ""
			if fence != "" && fence[0] == openFence[0] && len(fence) >= len(openFence) && strings.TrimSpace(rest) == "" {
				openFence, openLine = "", 0
			}
			continue
		}
		if fence != "" {
			openFence, openLine = fence, i+1
		}
	}
	return lines, openLine
}

// refuseOpenFence checks a proposed body with the line breaks that the stored task
// is read with, because a lone CR also starts a line there.
func refuseOpenFence(what, body string) error {
	if _, line := scanMarkdownFences(normalizeNewlines(body)); line > 0 {
		return openFenceError(what, line)
	}
	return nil
}

func openFenceError(what string, line int) error {
	return fmt.Errorf("%s opens a code fence at line %d and never closes it", what, line)
}

func normalizeNewlines(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// labelledText puts operator text after its label in a generated body. One line
// follows the label. More lines become a quote, because the readers look for
// headings, fences, fields, and notes at the start of a line, some of them after
// any indentation, so only a marker keeps them all out of the text (T-492).
func labelledText(label, text string) string {
	text = normalizeNewlines(text)
	if !strings.Contains(text, "\n") {
		return label + " " + text
	}
	return quotedText(label, text)
}

func quotedText(label, text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = "  >"
		if line != "" {
			lines[i] += " " + line
		}
	}
	return label + "\n" + strings.Join(lines, "\n")
}

func markdownFence(line string) (fence, rest string) {
	line = strings.TrimSuffix(line, "\r")
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if indent > 3 || indent == len(line) {
		return "", ""
	}
	line = line[indent:]
	marker := line[0]
	if marker != '`' && marker != '~' {
		return "", ""
	}
	length := 0
	for length < len(line) && line[length] == marker {
		length++
	}
	if length < 3 {
		return "", ""
	}
	rest = line[length:]
	if marker == '`' && strings.Contains(rest, "`") {
		return "", ""
	}
	return line[:length], rest
}
