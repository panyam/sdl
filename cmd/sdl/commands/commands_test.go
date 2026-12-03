package commands

import (
	"testing"

	"github.com/spf13/cobra"
)

// Cobra resolves a name to only one of two siblings that share it, so the
// other one can't be run (#64).
func TestNoDuplicateCommandNames(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		seen := map[string]bool{}
		for _, sub := range c.Commands() {
			names := append([]string{sub.Name()}, sub.Aliases...)
			for _, n := range names {
				if seen[n] {
					t.Errorf("%q has two subcommands named %q", c.CommandPath(), n)
				}
				seen[n] = true
			}
			walk(sub)
		}
	}
	walk(rootCmd)
}
