package hook

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/advt3/tacktic/internal/enroll"
)

// setup is a repository with one committed file and one new file, under a
// private HOME.
func setup(t *testing.T, enrolled bool) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	d := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", d}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(d, "new.go"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if enrolled {
		if _, _, err := enroll.Enroll(d); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func payload(t *testing.T, cwd, artifacts, command string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"cwd": cwd, "artifactDirectoryPath": artifacts, "terminationReason": "NO_TOOL_CALL",
		"tool_input": map[string]any{"command": command},
		"toolCall":   map[string]any{"args": map[string]any{"CommandLine": command}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFinishAndPullRequestShowTheReport(t *testing.T) {
	d := setup(t, true)
	a := t.TempDir()
	for _, agent := range []string{Claude, Antigravity, Vibe} {
		out := string(Handle(agent, Finish, payload(t, d, a, "")))
		if !strings.Contains(out, "lines: 1 changed") {
			t.Errorf("%s finish: %s", agent, out)
		}
		out = string(Handle(agent, PR, payload(t, d, a, "cd . && gh pr create --fill")))
		if agent == Antigravity { // shown at the next model call, once
			if out != "{}\n" {
				t.Errorf("antigravity pr: %s", out)
			}
			out = string(Handle(agent, Guard, payload(t, d, a, "")))
			if again := string(Handle(agent, Guard, payload(t, d, a, ""))); again != "{}\n" {
				t.Errorf("antigravity shows the report twice: %s", again)
			}
		}
		if !strings.Contains(out, "lines: 1 changed") {
			t.Errorf("%s pr: %s", agent, out)
		}
		if out := string(Handle(agent, PR, payload(t, d, a, "gh pr view"))); strings.Contains(out, "lines") {
			t.Errorf("%s other command: %s", agent, out)
		}
	}
}

func TestNotEnrolledSaysNothing(t *testing.T) {
	d := setup(t, false)
	for agent, want := range map[string]string{Claude: "", Vibe: "", Antigravity: "{}\n"} {
		for _, event := range []string{Finish, PR, Guard} {
			if out := string(Handle(agent, event, payload(t, d, t.TempDir(), "gh pr create"))); out != want {
				t.Errorf("%s %s: %q", agent, event, out)
			}
		}
	}
}

func TestBrokenCheckStopsTheAgent(t *testing.T) {
	d := setup(t, true)
	if out, err := exec.Command("git", "-C", d, "branch", "-m", "trunk").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out) // no default branch: check fails
	}
	for _, c := range []struct{ agent, event, stop string }{
		{Claude, Finish, `"continue":false`},
		{Claude, PR, `"continue":false`},
		{Antigravity, Guard, `"terminationBehavior":"terminate"`},
		{Antigravity, Finish, `"decision":"continue"`},
		{Antigravity, PR, `"decision":"deny"`},
		{Vibe, Guard, `"decision":"deny"`},
		{Vibe, PR, `"decision":"deny"`},
		{Vibe, Finish, `"system_message"`},
	} {
		out := string(Handle(c.agent, c.event, payload(t, d, t.TempDir(), "gh pr create")))
		if !strings.Contains(out, c.stop) || !strings.Contains(out, "no default branch found") {
			t.Errorf("%s %s: %s", c.agent, c.event, out)
		}
	}
	if out := string(Handle(Claude, Finish, []byte("not json"))); !strings.Contains(out, "cannot read the hook input") {
		t.Errorf("bad input: %s", out)
	}
}

// A binary that cannot run still stops the agent, through the real shell.
func TestCommandStopsWhenTheBinaryCannotRun(t *testing.T) {
	out, err := exec.Command("sh", "-c", command("/no such/it's", Claude, Finish)).Output()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Continue   *bool
		StopReason string
	}
	if err := json.Unmarshal(out, &got); err != nil || got.Continue == nil || *got.Continue || !strings.Contains(got.StopReason, "could not run") {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestConfigsNameEveryHook(t *testing.T) {
	for name, c := range map[string]struct {
		body  []byte
		wants []string
	}{
		"claude":      {ClaudeConfig("/b"), []string{`"Stop"`, `"PreToolUse"`}},
		"antigravity": {AntigravityConfig("/b"), []string{`"Stop"`, `"PreToolUse"`, `"PreInvocation"`}},
		"vibe":        {VibeConfig("/b"), []string{`"post_agent"`, `"pre_tool"`, `"pre_llm"`}},
	} {
		for _, w := range c.wants {
			if !strings.Contains(string(c.body), w) {
				t.Errorf("%s lacks %s:\n%s", name, w, c.body)
			}
		}
	}
}
