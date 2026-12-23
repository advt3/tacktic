package install

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fake struct {
	calls  []string
	failOn string
	once   bool // fail only the first matching call
}

func (f *fake) Has(string) bool { return false }

func (f *fake) Run(name string, args ...string) error {
	if name != "claude" {
		return errors.New("unexpected agent " + name)
	}
	j := strings.Join(args, " ")
	f.calls = append(f.calls, j)
	if f.failOn != "" && strings.Contains(j, f.failOn) {
		if f.once {
			f.failOn = ""
		}
		return errors.New("boom: " + j)
	}
	return nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestInstallThenUpgradeThenUninstall(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	plugin := filepath.Join(h, ".tacktic", "claude-plugin")

	if v, err := Installed(); err != nil || v != "" {
		t.Fatalf("before install: %q %v", v, err)
	}
	f := &fake{}
	if err := Install(f, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if v, _ := Installed(); v != "1.0.0" {
		t.Fatalf("installed %q", v)
	}
	if !exists(filepath.Join(plugin, "plugin", ".claude-plugin", "plugin.json")) {
		t.Fatal("plugin files not written")
	}
	if !strings.HasPrefix(f.calls[len(f.calls)-1], "plugin install tacktic@tacktic") {
		t.Fatalf("calls: %v", f.calls)
	}

	f = &fake{}
	if err := Install(f, "2.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if v, _ := Installed(); v != "2.0.0" {
		t.Fatalf("after upgrade %q", v)
	}
	if exists(plugin+".old") || exists(plugin+".new") {
		t.Fatal("staging directories left behind")
	}
	if !strings.Contains(f.calls[1], "plugin uninstall") {
		t.Fatalf("upgrade must unregister the old install first: %v", f.calls)
	}

	if err := Uninstall(&fake{}); err != nil {
		t.Fatal(err)
	}
	if v, _ := Installed(); v != "" || exists(plugin) {
		t.Fatalf("uninstall left files or record: %q", v)
	}
	if err := Uninstall(&fake{}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("second uninstall: %v", err)
	}
}

func TestFailedFirstInstallLeavesNothing(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	err := Install(&fake{failOn: "plugin install"}, "1.0.0", "/bin/tacktic")
	if err == nil {
		t.Fatal("expected an error")
	}
	if v, _ := Installed(); v != "" || exists(filepath.Join(h, ".tacktic", "claude-plugin")) {
		t.Fatal("failed install left files or a record")
	}
}

func TestFailedUpgradeRestoresPreviousInstall(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	f := &fake{failOn: "marketplace add", once: true}
	if err := Install(f, "2.0.0", "/bin/tacktic"); err == nil {
		t.Fatal("expected an error")
	}
	if v, _ := Installed(); v != "1.0.0" {
		t.Fatalf("record is %q, want the old 1.0.0", v)
	}
	b, err := os.ReadFile(filepath.Join(h, ".tacktic", "claude-plugin", "plugin", ".claude-plugin", "plugin.json"))
	if err != nil || !strings.Contains(string(b), "1.0.0") {
		t.Fatalf("old plugin files not restored: %v %s", err, b)
	}
}

func TestInstallFailsBeforeWritingWhenClaudeIsBroken(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := Install(&fake{failOn: "--version"}, "1.0.0", "/bin/tacktic"); err == nil {
		t.Fatal("expected an error")
	}
	if exists(filepath.Join(h, ".tacktic")) {
		t.Fatal("wrote files before checking claude")
	}
}

func TestUninstallKeepsRecordWhenUnregisterFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(&fake{failOn: "plugin uninstall"}); err == nil {
		t.Fatal("expected an error")
	}
	if v, _ := Installed(); v != "1.0.0" {
		t.Fatal("record dropped although uninstall failed")
	}
}

func TestExecRunnerMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := ExecRunner{}.Run("claude", "--version")
	if err == nil || !strings.Contains(err.Error(), "not found on PATH") {
		t.Fatalf("got %v", err)
	}
}
