// Package check measures the current change in a git repository against the
// targets. It is guidance: being over a target is a result, never an error.
package check

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/advt3/tacktic/internal/settings"
)

// Change is what differs from the base.
type Change struct {
	Paths []string // changed paths, slash separated, sorted
	Lines int      // added plus removed
}

// Measure reads the change in the git work tree containing dir against base,
// or against the merge-base with the default branch when base is empty.
func Measure(dir, base string) (Change, error) {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Change{}, fmt.Errorf("not inside a git repository: run this from a repository with a change to check")
	}
	root := strings.TrimSpace(top)
	mb, err := mergeBase(root, base)
	if err != nil {
		return Change{}, err
	}
	var c Change
	out, err := git(root, "diff", "--numstat", "--no-renames", "-z", mb)
	if err != nil {
		return c, err
	}
	for _, rec := range strings.Split(out, "\x00") {
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 {
			continue
		}
		c.Paths = append(c.Paths, f[2])
		if f[0] == "-" { // binary
			continue
		}
		a, err1 := strconv.Atoi(f[0])
		d, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			return c, fmt.Errorf("unexpected output from git diff: %q", rec)
		}
		c.Lines += a + d
	}
	out, err = git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return c, err
	}
	for _, p := range strings.Split(out, "\x00") {
		if p == "" {
			continue
		}
		n, err := countLines(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return c, err
		}
		c.Paths = append(c.Paths, p)
		c.Lines += n
	}
	sort.Strings(c.Paths)
	return c, nil
}

// countLines counts the lines of a regular text file; anything else is zero.
func countLines(p string) (int, error) {
	if i, err := os.Lstat(p); err != nil || !i.Mode().IsRegular() {
		return 0, err
	}
	b, err := os.ReadFile(p)
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return 0, err
	}
	n := bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n, nil
}

func mergeBase(root, base string) (string, error) {
	cands := []string{base}
	if base == "" {
		cands = []string{"origin/HEAD", "origin/main", "main", "master"}
	}
	for _, ref := range cands {
		if _, err := git(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
			continue
		}
		mb, err := git(root, "merge-base", "HEAD", ref)
		if err != nil {
			return "", fmt.Errorf("cannot compare HEAD with %q: %w", ref, err)
		}
		return strings.TrimSpace(mb), nil
	}
	if base != "" {
		return "", fmt.Errorf("unknown base %q: pass a branch, tag or commit that exists", base)
	}
	return "", fmt.Errorf("no default branch found (tried %s): pass one with --base <ref>", strings.Join(cands, ", "))
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return string(out), nil
}

// Dirs returns the distinct directories that directly contain changed paths.
func (c Change) Dirs() []string {
	seen := map[string]bool{}
	var dirs []string
	for _, p := range c.Paths {
		if d := path.Dir(p); !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// Risky returns the changed paths that match a risk surface pattern.
func (c Change) Risky(patterns []string) []string {
	var out []string
	for _, p := range c.Paths {
		for _, pat := range patterns {
			if Match(pat, p) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// Match reports whether name matches the glob pattern. Both are slash
// separated; a "**" segment matches any number of directories, including none.
func Match(pattern, name string) bool {
	return match(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func match(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if match(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

// Report renders the change against the targets, sprawl first, one line per signal.
func Report(c Change, s settings.Settings) string {
	var b strings.Builder
	signal := func(name string, n, target int, unit string) {
		state := "within target"
		if n > target {
			state = "over target"
		}
		fmt.Fprintf(&b, "%s: %d %s (aim for %d or fewer): %s\n", name, n, unit, target, state)
	}
	signal("files", len(c.Paths), int(s.Sprawl.TargetFiles), "changed")
	signal("directories", len(c.Dirs()), int(s.Sprawl.TargetDirs), "touched")
	signal("lines", c.Lines, int(s.Size.TargetDiffLines), "changed")
	if risky := c.Risky(s.RiskSurfaces); len(risky) == 0 {
		b.WriteString("risk surfaces: none touched\n")
	} else {
		fmt.Fprintf(&b, "risk surfaces: %d touched, go slowly here\n", len(risky))
		for _, p := range risky {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	b.WriteString("This is guidance only: no plan or approval is needed.\n")
	return b.String()
}
