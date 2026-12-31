package install

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type agyFake struct {
	calls  []string
	failOn string
}

func (f *agyFake) Has(n string) bool { return n == "agy" }

func (f *agyFake) Run(name string, args ...string) error {
	j := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, j)
	if f.failOn != "" && strings.Contains(j, f.failOn) {
		return errors.New("boom: " + j)
	}
	return nil
}

func agyRig(t *testing.T) (string, string) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	return h, filepath.Join(h, ".tacktic", "agy-plugin")
}

func TestUpdateAgySkillsRendersValidatesInstallsAndUndoRestores(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if _, err := UpdateAgySkills(&agyFake{}, "1.0.0", "/b", nil); err == nil || !strings.Contains(err.Error(), "run tacktic install first") {
		t.Fatalf("before install: %v", err)
	}
	_, dir := agyRig(t)
	f := &agyFake{}
	fin, err := UpdateAgySkills(f, "1.2.3", "/b", map[string][]byte{"a/SKILL.md": []byte("a1")})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || f.calls[0] != "agy plugin validate "+dir || f.calls[1] != "agy plugin install "+dir {
		t.Fatalf("calls: %v", f.calls)
	}
	m, _ := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if !strings.Contains(string(m), `"version": "1.2.3"`) || !strings.Contains(string(m), `"name": "tacktic"`) {
		t.Fatalf("manifest: %s", m)
	}
	if s, _ := os.ReadFile(filepath.Join(dir, "hooks.json")); !strings.Contains(string(s), "hook antigravity guard") {
		t.Fatalf("hooks: %s", s)
	}
	if s, _ := os.ReadFile(filepath.Join(dir, ".tacktic-schema")); !strings.Contains(string(s), "schema: 1") {
		t.Fatalf("schema file: %s", s)
	}
	fin(true)
	fin2, err := UpdateAgySkills(f, "1.2.4", "/b", map[string][]byte{"b/SKILL.md": []byte("b1")})
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "skills", "a")) || !exists(filepath.Join(dir, "skills", "b", "SKILL.md")) {
		t.Fatal("plugin not replaced")
	}
	fin2(false)
	if !exists(filepath.Join(dir, "skills", "a", "SKILL.md")) || exists(filepath.Join(dir, "skills", "b")) || exists(dir+".old") {
		t.Fatal("undo did not restore the previous plugin")
	}
	if last := f.calls[len(f.calls)-1]; last != "agy plugin install "+dir {
		t.Fatalf("previous plugin not installed again: %s", last)
	}
}

func TestUpdateAgySkillsFailureLeavesNothingNew(t *testing.T) {
	for _, step := range []string{"validate", "install"} {
		_, dir := agyRig(t)
		if _, err := UpdateAgySkills(&agyFake{failOn: step}, "1.0.0", "/b", map[string][]byte{"a/SKILL.md": []byte("a")}); err == nil {
			t.Fatalf("%s: expected an error", step)
		}
		if exists(dir) || exists(dir+".old") || exists(dir+".new") {
			t.Fatalf("%s: left files behind", step)
		}
	}
}

func TestUpdateAgySkillsFirstInstallUndoUninstalls(t *testing.T) {
	_, dir := agyRig(t)
	f := &agyFake{}
	fin, err := UpdateAgySkills(f, "1.0.0", "/b", nil)
	if err != nil {
		t.Fatal(err)
	}
	fin(false)
	if exists(dir) || f.calls[len(f.calls)-1] != "agy plugin uninstall tacktic" {
		t.Fatalf("undo of a first install: %v", f.calls)
	}
}

func TestUninstallRemovesOnlyTacktic(t *testing.T) {
	_, dir := agyRig(t)
	f := &agyFake{}
	if _, err := UpdateAgySkills(f, "1.0.0", "/b", nil); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := Uninstall(f); err != nil {
		t.Fatal(err)
	}
	if exists(dir) {
		t.Fatal("agy-plugin left behind")
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "agy") && c != "agy plugin uninstall tacktic" {
			t.Fatalf("unexpected agy call: %s", c)
		}
	}
}

func TestUninstallKeepsRecordWhenAgyUninstallFails(t *testing.T) {
	_, dir := agyRig(t)
	f := &agyFake{}
	UpdateAgySkills(f, "1.0.0", "/b", nil)
	f.failOn = "agy plugin uninstall"
	if err := Uninstall(f); err == nil {
		t.Fatal("expected an error")
	}
	if v, _ := Installed(); v == "" || !exists(dir) {
		t.Fatal("record or folder dropped although agy uninstall failed")
	}
}

func TestUninstallWithoutAgyFolderDoesNotCallAgy(t *testing.T) {
	agyRig(t)
	f := &agyFake{}
	if err := Uninstall(f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "agy") {
			t.Fatalf("agy called: %s", c)
		}
	}
}
