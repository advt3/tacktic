package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/advt3/tacktic/internal/settings"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir,
		"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo is a repository on main with one committed two-line file.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	d := t.TempDir()
	gitIn(t, d, "init", "-q")
	gitIn(t, d, "checkout", "-q", "-b", "main")
	put(t, d, "a.txt", "one\ntwo\n")
	gitIn(t, d, "add", ".")
	gitIn(t, d, "commit", "-q", "-m", "init")
	return d
}

func TestMeasureCountsEditedAndNewFiles(t *testing.T) {
	d := repo(t)
	put(t, d, "a.txt", "one\nTWO\nthree\n") // +2 -1 against the commit
	put(t, d, "sub/new.txt", "x\ny\nz\n")   // untracked, 3 lines
	put(t, d, "bin.dat", "a\x00b\x00")      // untracked binary counts as a path, zero lines

	c, err := Measure(d, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.txt", "bin.dat", "sub/new.txt"}; !reflect.DeepEqual(c.Paths, want) {
		t.Fatalf("paths %v, want %v", c.Paths, want)
	}
	if c.Lines != 6 {
		t.Fatalf("lines %d, want 6", c.Lines)
	}
	if want := []string{".", "sub"}; !reflect.DeepEqual(c.Dirs(), want) {
		t.Fatalf("dirs %v, want %v", c.Dirs(), want)
	}
}

func TestMeasureFindsRiskSurfacesTrackedAndNew(t *testing.T) {
	d := repo(t)
	put(t, d, ".github/workflows/ci.yml", "on: push\n")
	gitIn(t, d, "add", ".")
	gitIn(t, d, "commit", "-q", "-m", "ci")
	put(t, d, ".github/workflows/ci.yml", "on: pull_request\n")
	put(t, d, "db/migrations/001.sql", "select 1;\n")
	put(t, d, "README.md", "hi\n")

	c, err := Measure(d, "HEAD~1", []string{".github/**", "**/migrations/**"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".github/workflows/ci.yml", "db/migrations/001.sql"}
	if !reflect.DeepEqual(c.Risky, want) {
		t.Fatalf("risky %v, want %v", c.Risky, want)
	}
}

func TestMeasureNoChange(t *testing.T) {
	c, err := Measure(repo(t), "", nil)
	if err != nil || len(c.Paths) != 0 || c.Lines != 0 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestMeasureErrors(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	if _, err := Measure(t.TempDir(), "", nil); err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Fatalf("outside a repo: %v", err)
	}
	d := repo(t)
	if _, err := Measure(d, "no-such-ref", nil); err == nil || !strings.Contains(err.Error(), `unknown base "no-such-ref"`) {
		t.Fatalf("unknown base: %v", err)
	}
	gitIn(t, d, "branch", "-m", "trunk")
	if _, err := Measure(d, "", nil); err == nil || !strings.Contains(err.Error(), "no default branch found") {
		t.Fatalf("no default branch: %v", err)
	}
}

func TestReportStatesOverAndWithinTarget(t *testing.T) {
	var s settings.Settings
	s.Sprawl.TargetFiles, s.Sprawl.TargetDirs, s.Size.TargetDiffLines = 2, 1, 100
	s.Size.StopDiffLines = 200
	s.Sprawl.StopFiles = 5
	c := Change{Paths: []string{"a/x", "b/y", "b/z"}, Lines: 100, Other: 40, Risky: []string{"b/y"}}
	out := Report(c, s)
	for _, want := range []string{
		"files: 3 changed (aim for 2 or fewer): over target",
		"directories: 2 touched (aim for 1 or fewer): over target",
		"lines: 100 changed, 60 production and 40 tests and config (aim for 100 or fewer): within target",
		"risk surfaces: 1 touched, go slowly here\n  b/y\n",
		"carry on. Above 5 changed files or 200 changed lines, stop",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if out := Report(Change{}, s); !strings.Contains(out, "risk surfaces: none touched") {
		t.Errorf("empty change:\n%s", out)
	}
}

func TestMeasureSeparatesTestAndConfigLines(t *testing.T) {
	d := repo(t)
	put(t, d, "a.txt", "one\ntwo\nthree\n")        // production, tracked, 1 line
	put(t, d, "main.go", strings.Repeat("x\n", 2)) // production, 2 lines
	put(t, d, "main_test.go", strings.Repeat("x\n", 3))
	put(t, d, "pkg/testdata/in.txt", strings.Repeat("x\n", 4))
	put(t, d, "ci.yml", strings.Repeat("x\n", 5))
	gitIn(t, d, "add", "ci.yml") // staged counts the same as untracked

	c, err := Measure(d, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Lines != 15 || c.Other != 12 {
		t.Fatalf("lines %d, tests and config %d, want 15 and 12", c.Lines, c.Other)
	}
}
