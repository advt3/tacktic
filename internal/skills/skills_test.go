package skills

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const good = "---\nname: a\ndescription: Does a.\n---\n\n# A\n"

func TestPackAddsStatusLineAndTool(t *testing.T) {
	src := t.TempDir()
	write(t, src, "a/SKILL.md", good)
	write(t, src, "a/ref/notes.md", "notes")
	write(t, src, "b/SKILL.md", "---\nname: b\ndescription: B\nallowed-tools: Bash(ls)\n---\nbody\n")
	write(t, src, ".hidden/x", "ignored")
	write(t, src, "README.md", "ignored")
	p, err := Pack(src, "/opt/it's/tacktic", Claude)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Names, ",") != "a,b" {
		t.Fatalf("names %v", p.Names)
	}
	a := string(p.Files["a/SKILL.md"])
	for _, want := range []string{"allowed-tools: Bash(/opt/it's/tacktic status)", "!`'/opt/it'\\''s/tacktic' status`", "# A"} {
		if !strings.Contains(a, want) {
			t.Errorf("a/SKILL.md lacks %q:\n%s", want, a)
		}
	}
	if string(p.Files["a/ref/notes.md"]) != "notes" {
		t.Error("extra file not carried")
	}
	if b := string(p.Files["b/SKILL.md"]); !strings.Contains(b, "allowed-tools: Bash(ls), Bash(/opt/it's/tacktic status)") {
		t.Errorf("existing allowed-tools not extended:\n%s", b)
	}
}

func TestPackStopsAtTheFirstProblem(t *testing.T) {
	cases := map[string]string{
		"no frontmatter": "# A\n",
		"not closed":     "---\nname: a\n",
		"bad yaml":       "---\nname: [\n---\n",
		"wrong name":     "---\nname: z\ndescription: d\n---\n",
		"no description": "---\nname: a\n---\n",
		"tools list":     "---\nname: a\ndescription: d\nallowed-tools:\n  - Bash(ls)\n---\n",
	}
	for name, md := range cases {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			write(t, src, "a/SKILL.md", md)
			if _, err := Pack(src, "/bin/t", Claude); err == nil || !strings.Contains(err.Error(), "skill a") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestPackSourceProblems(t *testing.T) {
	if _, err := Pack(filepath.Join(t.TempDir(), "missing"), "/bin/t", Claude); err == nil || !strings.Contains(err.Error(), "skills source") {
		t.Fatalf("missing source: %v", err)
	}
	if _, err := Pack(t.TempDir(), "/bin/t", Claude); err == nil || !strings.Contains(err.Error(), "no skill folders") {
		t.Fatalf("empty source: %v", err)
	}
	src := t.TempDir()
	write(t, src, "a/other.md", "x")
	if _, err := Pack(src, "/bin/t", Claude); err == nil || !strings.Contains(err.Error(), "SKILL.md") {
		t.Fatalf("no SKILL.md: %v", err)
	}
	src = t.TempDir()
	write(t, src, "a/SKILL.md", good)
	os.Symlink("/etc/hostname", filepath.Join(src, "a", "link"))
	if _, err := Pack(src, "/bin/t", Claude); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("symlink: %v", err)
	}
	// CRLF and an end-of-file closing marker are accepted.
	src = t.TempDir()
	write(t, src, "a/SKILL.md", "---\r\nname: a\r\ndescription: d\r\n---")
	if _, err := Pack(src, "/bin/t", Claude); err != nil {
		t.Fatalf("crlf: %v", err)
	}
}

// The Claude output must stay byte for byte what it was before flavors existed.
func TestClaudeOutputIsUnchanged(t *testing.T) {
	p, err := Pack("testdata/src", "/opt/it's/tacktic", Claude)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	err = filepath.WalkDir("testdata/claude", func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("testdata/claude", f)
		want, _ := os.ReadFile(f)
		if !bytes.Equal(p.Files[filepath.ToSlash(rel)], want) {
			t.Errorf("%s differs from the recorded Claude output:\n%s", rel, p.Files[filepath.ToSlash(rel)])
		}
		n++
		return nil
	})
	if err != nil || n != len(p.Files) {
		t.Fatalf("recorded %d files, packed %d (%v)", n, len(p.Files), err)
	}
}

func TestPlainKeepsNameAndDescriptionWithoutClaudeSettings(t *testing.T) {
	src := t.TempDir()
	write(t, src, "a/SKILL.md", "---\nname: a\ndescription: Does a.\nallowed-tools:\n  - Bash(ls)\nversion: 2\n---\n# A\n")
	write(t, src, "b/SKILL.md", "---\nname: b\ndescription: B\nallowed-tools: Bash(ls), Read\n---\nbody\n")
	p, err := Pack(src, "/opt/it's/tacktic", Plain)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range p.Names {
		s := string(p.Files[n+"/SKILL.md"])
		for _, bad := range []string{"allowed-tools", "Bash(", "!`", "- Bash"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s keeps %q:\n%s", n, bad, s)
			}
		}
		for _, want := range []string{"name: " + n + "\n", "description: ", "Run `'/opt/it'\\''s/tacktic' status` first", "this skill does not apply"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %q:\n%s", n, want, s)
			}
		}
	}
	if a := string(p.Files["a/SKILL.md"]); !strings.Contains(a, "version: 2\n") || !strings.Contains(a, "# A") {
		t.Errorf("other lines lost:\n%s", a)
	}
}

func TestPlainStopsAtTheFirstProblem(t *testing.T) {
	src := t.TempDir()
	write(t, src, "a/SKILL.md", "---\nname: z\ndescription: d\n---\n")
	if _, err := Pack(src, "/bin/t", Plain); err == nil || !strings.Contains(err.Error(), "skill a") {
		t.Fatalf("got %v", err)
	}
}
