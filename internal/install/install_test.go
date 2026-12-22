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

	if err := Install(ExecClaude{}, "0.1.0+20261222T0704Z", "/bin/true"); err != nil {
		t.Fatal(err)
	}
	list, _ := exec.Command("claude", "plugin", "list").CombinedOutput()
	if !strings.Contains(string(list), "tacktic@tacktic") {
		t.Fatalf("plugin not registered:\n%s", list)
	}
	if err := Install(ExecClaude{}, "0.2.0+20270101T0000Z", "/bin/true"); err != nil {
		t.Fatal(err)
	}
	list, _ = exec.Command("claude", "plugin", "list").CombinedOutput()
	if !strings.Contains(string(list), "0.2.0") || strings.Contains(string(list), "0.1.0") {
		t.Fatalf("upgrade did not replace the old version:\n%s", list)
	}
	if err := Uninstall(ExecClaude{}); err != nil {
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
