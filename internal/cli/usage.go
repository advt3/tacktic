package cli

import (
	"fmt"
	"io"
	"strings"
)

// Usage renders the command reference in docs/usage.md from the command definitions.
func Usage() (string, error) {
	var c commands
	k, err := parser(&c, io.Discard, io.Discard)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# Usage\n\n")
	b.WriteString("<!-- Built by `task docs` from the command help in internal/cli/cli.go. Edit that file, not this one. -->\n\n")
	fmt.Fprintf(&b, "%s\n", k.Model.Help)
	for _, n := range k.Model.Children {
		if n.Hidden {
			continue
		}
		fmt.Fprintf(&b, "\n## tacktic %s\n\n%s\n", n.Name, n.Help)
		if n.Detail != "" {
			fmt.Fprintf(&b, "\n%s\n", n.Detail)
		}
		var flags []string
		for _, f := range n.Flags {
			if !f.Hidden {
				flags = append(flags, fmt.Sprintf("- `--%s`: %s", f.Name, f.Help))
			}
		}
		if len(flags) > 0 {
			fmt.Fprintf(&b, "\n%s\n", strings.Join(flags, "\n"))
		}
	}
	return b.String(), nil
}
