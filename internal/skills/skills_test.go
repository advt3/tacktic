package skills

import (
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
	p, err := Pack(src, "/opt/it's/tacktic")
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
			if _, err := Pack(src, "/bin/t"); err == nil || !strings.Contains(err.Error(), "skill a") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestPackSourceProblems(t *testing.T) {
	if _, err := Pack(filepath.Join(t.TempDir(), "missing"), "/bin/t"); err == nil || !strings.Contains(err.Error(), "skills source") {
		t.Fatalf("missing source: %v", err)
	}
	if _, err := Pack(t.TempDir(), "/bin/t"); err == nil || !strings.Contains(err.Error(), "no skill folders") {
		t.Fatalf("empty source: %v", err)
	}
	src := t.TempDir()
	write(t, src, "a/other.md", "x")
	if _, err := Pack(src, "/bin/t"); err == nil || !strings.Contains(err.Error(), "SKILL.md") {
		t.Fatalf("no SKILL.md: %v", err)
	}
	src = t.TempDir()
	write(t, src, "a/SKILL.md", good)
	os.Symlink("/etc/hostname", filepath.Join(src, "a", "link"))
	if _, err := Pack(src, "/bin/t"); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("symlink: %v", err)
	}
	// CRLF and an end-of-file closing marker are accepted.
	src = t.TempDir()
	write(t, src, "a/SKILL.md", "---\r\nname: a\r\ndescription: d\r\n---")
	if _, err := Pack(src, "/bin/t"); err != nil {
		t.Fatalf("crlf: %v", err)
	}
}
