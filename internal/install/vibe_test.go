package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateVibeSkillsWritesFolderAndFragmentAndUndoRestores(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("VIBE_HOME", "")
	if _, err := UpdateVibeSkills("v", "/b", nil); err == nil || !strings.Contains(err.Error(), "run tacktic install first") {
		t.Fatalf("before install: %v", err)
	}
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(h, ".tacktic", "vibe-skills")
	frag := filepath.Join(h, ".vibe", "config.d", "tacktic.toml")
	hooks := filepath.Join(h, ".vibe", "plugins", "tacktic", "ai.mistral.vibe", "hooks.toml")

	fin, err := UpdateVibeSkills("v", "/b", map[string][]byte{"a/SKILL.md": []byte("a1")})
	if err != nil {
		t.Fatal(err)
	}
	fin(false) // first write undone: nothing left
	if exists(dir) || exists(frag) || exists(hooks) {
		t.Fatal("fin of a first write left files")
	}

	if _, err := UpdateVibeSkills("v", "/b", map[string][]byte{"a/SKILL.md": []byte("a1")}); err != nil {
		t.Fatal(err)
	}
	fin, err = UpdateVibeSkills("v", "/b", map[string][]byte{"b/SKILL.md": []byte("b1")})
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "a")) || !exists(filepath.Join(dir, "b", "SKILL.md")) {
		t.Fatal("folder not replaced")
	}
	fin(false)
	if b, _ := os.ReadFile(filepath.Join(dir, "a", "SKILL.md")); string(b) != "a1" || exists(filepath.Join(dir, "b")) {
		t.Fatalf("fin did not restore: %q", b)
	}
	if !exists(frag) || !exists(hooks) || exists(dir+".old") || exists(dir+".new") {
		t.Fatal("fragment lost or staging left behind")
	}
}

func TestUpdateVibeSkillsFailsWhenFragmentCannotBeWritten(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("VIBE_HOME", filepath.Join(h, "vh"))
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateVibeSkills("v", "/b", map[string][]byte{"a/SKILL.md": []byte("a1")}); err != nil {
		t.Fatal(err)
	}
	frag := filepath.Join(h, "vh", "config.d", "tacktic.toml")
	os.Remove(frag)
	os.Mkdir(frag, 0o755) // a directory in the way
	if _, err := UpdateVibeSkills("v", "/b", map[string][]byte{"b/SKILL.md": []byte("b1")}); err == nil {
		t.Fatal("expected an error")
	}
	if b, _ := os.ReadFile(filepath.Join(h, ".tacktic", "vibe-skills", "a", "SKILL.md")); string(b) != "a1" {
		t.Fatal("previous skills not restored")
	}
}

func TestUpdateVibeSkillsFinishKeepDropsOldCopy(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("VIBE_HOME", "")
	if err := Install(&fake{}, "1.0.0", "/bin/tacktic"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"a", "b"} {
		fin, err := UpdateVibeSkills("v", "/b", map[string][]byte{c + "/SKILL.md": []byte(c)})
		if err != nil {
			t.Fatal(err)
		}
		fin(true)
	}
	if exists(filepath.Join(h, ".tacktic", "vibe-skills.old")) || !exists(filepath.Join(h, ".tacktic", "vibe-skills", "b")) {
		t.Fatal("old copy left behind or new one missing")
	}
}
