package install

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Runs the real claude CLI against a temp config dir. Skipped when claude is
// not installed (for example in CI). The real ~/.claude is never touched.
func TestRealClaudeKeepsOtherSettings(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}
	h := t.TempDir()
	cfg := filepath.Join(h, ".claude")
	t.Setenv("HOME", h)
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	os.MkdirAll(cfg, 0o755)
	seed := `{"theme":"dark","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo mine"}]}]},"enabledPlugins":{"other@elsewhere":true}}`
	os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(seed), 0o644)

	if err := Install(ExecRunner{}, "0.1.0+20261222T0704Z", "/bin/true"); err != nil {
		t.Fatal(err)
	}
	list, _ := exec.Command("claude", "plugin", "list").CombinedOutput()
	if !strings.Contains(string(list), "tacktic@tacktic") {
		t.Fatalf("plugin not registered:\n%s", list)
	}
	if err := Install(ExecRunner{}, "0.2.0+20270101T0000Z", "/bin/true"); err != nil {
		t.Fatal(err)
	}
	list, _ = exec.Command("claude", "plugin", "list").CombinedOutput()
	if !strings.Contains(string(list), "0.2.0") || strings.Contains(string(list), "0.1.0") {
		t.Fatalf("upgrade did not replace the old version:\n%s", list)
	}
	if err := Uninstall(ExecRunner{}); err != nil {
		t.Fatal(err)
	}
	list, _ = exec.Command("claude", "plugin", "list").CombinedOutput()
	if strings.Contains(string(list), "tacktic@tacktic") {
		t.Fatalf("plugin still registered:\n%s", list)
	}

	var got, want map[string]any
	b, _ := os.ReadFile(filepath.Join(cfg, "settings.json"))
	json.Unmarshal(b, &got)
	json.Unmarshal([]byte(seed), &want)
	for _, k := range []string{"theme", "hooks"} {
		g, _ := json.Marshal(got[k])
		w, _ := json.Marshal(want[k])
		if string(g) != string(w) {
			t.Errorf("%s changed: %s", k, g)
		}
	}
	if ep, _ := got["enabledPlugins"].(map[string]any); ep["other@elsewhere"] != true || ep["tacktic@tacktic"] != nil {
		t.Errorf("enabledPlugins: %v", got["enabledPlugins"])
	}
}

func skillsDir(h string) string {
	return filepath.Join(h, ".tacktic", "claude-plugin", "plugin", "skills")
}

func TestUpdateSkillsReplacesOnlyWhatItPacked(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := UpdateSkills("/src", []string{"a"}, nil); err == nil || !strings.Contains(err.Error(), "run tacktic install first") {
		t.Fatalf("before install: %v", err)
	}
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSkills("/src", []string{"a", "b"}, map[string][]byte{"a/SKILL.md": []byte("a1"), "b/x/SKILL.md": []byte("b1")}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSkills("/src", []string{"a"}, map[string][]byte{"a/SKILL.md": []byte("a2")}); err != nil {
		t.Fatal(err)
	}
	d := skillsDir(h)
	if b, _ := os.ReadFile(filepath.Join(d, "a", "SKILL.md")); string(b) != "a2" {
		t.Fatalf("a not replaced: %q", b)
	}
	if exists(filepath.Join(d, "b")) || !exists(filepath.Join(d, "sample", "SKILL.md")) {
		t.Fatal("b should be gone and the built-in sample kept")
	}
	if exists(d+".new") || exists(d+".old") {
		t.Fatal("staging directories left behind")
	}
	rec, _ := os.ReadFile(filepath.Join(h, ".tacktic", "skills.yaml"))
	if !strings.Contains(string(rec), "schema: 1") || !strings.Contains(string(rec), "source: /src") {
		t.Fatalf("record: %s", rec)
	}
}

func TestUpdateSkillsFailuresChangeNothing(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSkills("/src", []string{"a"}, map[string][]byte{"a/SKILL.md": []byte("a1")}); err != nil {
		t.Fatal(err)
	}
	d := skillsDir(h)
	if err := UpdateSkills("/src", []string{"sample"}, map[string][]byte{"sample/SKILL.md": []byte("x")}); err == nil || !strings.Contains(err.Error(), "clashes") {
		t.Fatalf("clash: %v", err)
	}
	// A file where a directory is needed makes the write fail mid-way.
	err := UpdateSkills("/src", []string{"z"}, map[string][]byte{"z": []byte("f"), "z/SKILL.md": []byte("x")})
	if err == nil {
		t.Fatal("expected a write error")
	}
	if b, _ := os.ReadFile(filepath.Join(d, "a", "SKILL.md")); string(b) != "a1" || exists(filepath.Join(d, "z")) {
		t.Fatal("failed update changed the plugin")
	}
	os.WriteFile(filepath.Join(h, ".tacktic", "skills.yaml"), []byte("schema: 9\n"), 0o644)
	if err := UpdateSkills("/src", []string{"a"}, nil); err == nil || !strings.Contains(err.Error(), "upgrade tacktic") {
		t.Fatalf("newer schema: %v", err)
	}
}

func TestUpdateSkillsRestoresWhenRecordCannotBeSaved(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(h, ".tacktic", "skills.yaml"), 0o755) // cannot be replaced by a file
	os.WriteFile(filepath.Join(h, ".tacktic", "skills.yaml", "keep"), nil, 0o644)
	if err := UpdateSkills("/src", []string{"a"}, map[string][]byte{"a/SKILL.md": []byte("x")}); err == nil {
		t.Fatal("expected an error")
	}
	d := skillsDir(h)
	if exists(filepath.Join(d, "a")) || !exists(filepath.Join(d, "sample")) {
		t.Fatal("previous skills not restored")
	}
}
