// Package check measures the current change in a git repository against the
// targets. Being over a target or a stop size is a result, never an error.
package check

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/advt3/tacktic/internal/settings"
)

// Change is what differs from the base.
type Change struct {
	Paths []string // changed paths, slash separated, sorted
	Lines int      // added plus removed
	Other int      // the part of Lines in tests and config; the rest is production
	Risky []string // changed paths matching a risk surface pattern, sorted
}

// otherPatterns are the paths whose lines count as tests and config.
var otherPatterns = []string{
	"**/*_test.*", "**/*.test.*", "**/*.spec.*", "**/test_*.py", "**/*Test.java", "**/*Test.kt",
	"**/test/**", "**/tests/**", "**/testdata/**",
	"**/*.yaml", "**/*.yml", "**/*.json", "**/*.toml", "**/*.xml", "**/*.ini", "**/*.cfg",
	"**/*.conf", "**/*.properties", "**/*.lock", "**/go.mod", "**/go.sum", "**/.gitignore",
}

// Measure reads the change in the git work tree containing dir against base,
// or against the merge-base with the default branch when base is empty. Git
// matches the risk surface patterns, as glob pathspecs.
func Measure(dir, base string, patterns []string) (Change, error) {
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
	lines := map[string]int{}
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
		lines[f[2]] = a + d
	}
	out, err = git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return c, err
	}
	for _, p := range strings.Split(out, "\x00") {
		if p == "" {
			continue
		}
		n, err := newFileLines(root, p)
		if err != nil {
			return c, err
		}
		c.Paths = append(c.Paths, p)
		c.Lines += n
		lines[p] = n
	}
	sort.Strings(c.Paths)
	other, err := matching(root, mb, otherPatterns)
	if err != nil {
		return c, err
	}
	for _, p := range other {
		c.Other += lines[p]
	}
	c.Risky, err = matching(root, mb, patterns)
	return c, err
}

// matching returns the changed paths, tracked or not, that match any of the
// glob patterns, sorted.
func matching(root, mb string, patterns []string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	specs := make([]string, len(patterns))
	for i, p := range patterns {
		specs[i] = ":(glob)" + p
	}
	var paths []string
	for _, args := range [][]string{
		{"diff", "--name-only", "--no-renames", "-z", mb, "--"},
		{"ls-files", "--others", "--exclude-standard", "-z", "--"},
	} {
		out, err := git(root, append(args, specs...)...)
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// newFileLines counts the lines of an untracked file using git; binary files are zero.
func newFileLines(root, p string) (int, error) {
	cmd := exec.Command("git", "-C", root, "diff", "--no-index", "--numstat", "--", "/dev/null", p)
	out, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) { // 1 means the files differ
		return 0, fmt.Errorf("git diff --no-index %s: %w", p, err)
	}
	f := strings.Fields(string(out))
	if len(f) < 2 || f[0] == "-" {
		return 0, nil
	}
	return strconv.Atoi(f[0])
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
	stop := len(c.Paths) > int(s.Sprawl.StopFiles) || c.Lines > int(s.Size.StopDiffLines)
	signal("lines", c.Lines, int(s.Size.TargetDiffLines), fmt.Sprintf("changed, %d production and %d tests and config", c.Lines-c.Other, c.Other))
	if risky := c.Risky; len(risky) == 0 {
		b.WriteString("risk surfaces: none touched\n")
	} else {
		fmt.Fprintf(&b, "risk surfaces: %d touched, go slowly here\n", len(risky))
		for _, p := range risky {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	if stop {
		fmt.Fprintf(&b, "stop and ask: %s\n", s.StopRule())
	} else {
		fmt.Fprintf(&b, "carry on. %s\n", s.StopRule())
	}
	return b.String()
}
