package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// T-490: a mistyped subcommand must not look like a successful call.
func TestCommandGroupsRefuseUnknownSubcommands(t *testing.T) {
	t.Chdir(t.TempDir())
	root := newRootCmd(nil)
	// As on execution, so that the group is found even if newRootCmd omits it.
	root.InitDefaultCompletionCmd()
	for _, group := range commandGroups(root) {
		t.Run(group, func(t *testing.T) {
			words := strings.Fields(group)
			want := `unknown command "lsit" for "taskrail ` + group + `"`
			for _, surplus := range [][]string{{"lsit"}, {"lsit", "--json"}} {
				stdout, _, err := runRootSplit(t, slices.Concat(words, surplus)...)
				if err == nil || !strings.Contains(err.Error(), want) || stdout != "" {
					t.Errorf("%v: error = %v, stdout = %q, want only %s", surplus, err, stdout, want)
				}
			}
			for _, args := range [][]string{words, slices.Concat(words, []string{"--help"}), slices.Concat([]string{"help"}, words)} {
				stdout, _, err := runRootSplit(t, args...)
				if err != nil || !strings.Contains(stdout, "taskrail "+group+" [command]") {
					t.Errorf("%v: error = %v, stdout = %q, want the help of the group", args, err, stdout)
				}
			}
		})
	}

	// Cobra can take the word behind a flag for its value and then select the
	// group, so these name real commands and only the flag is wrong.
	for _, args := range [][]string{
		{"lock", "--json", "status"}, {"lock", "--help", "status", "--json"}, {"--version", "status", "--json"},
	} {
		if _, _, err := runRootSplit(t, args...); err == nil || err.Error() != "unknown flag: --json" {
			t.Errorf("%v: error = %v, want the unknown flag", args, err)
		}
	}
}

// commandGroups lists every command below parent that has subcommands, so a new
// group cannot miss its guard unnoticed.
func commandGroups(parent *cobra.Command) []string {
	var groups []string
	for _, cmd := range parent.Commands() {
		if cmd.HasSubCommands() {
			groups = append(append(groups, machineCommandPath(cmd)), commandGroups(cmd)...)
		}
	}
	return groups
}
