package main

import (
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

func TestRenderLocalPromoteTextIncludesPreservedAndRemovedExclusions(t *testing.T) {
	text := renderLocalPromoteText(taskrail.LocalPromoteResult{
		Preserved:         []taskrail.LocalPromoteEntry{{Path: ".gitignore", Kind: "config"}},
		RemovedExclusions: []string{".agents/skills/taskrail-repair"},
	})
	for _, want := range []string{"preserve: .gitignore (config)", "remove exclusion: .agents/skills/taskrail-repair"} {
		if !strings.Contains(text, want) {
			t.Fatalf("promotion text = %q, want %q", text, want)
		}
	}
}
