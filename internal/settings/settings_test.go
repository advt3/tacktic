package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	s, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if s.Sprawl.TargetFiles != 10 || s.Sprawl.StopFiles != 15 || s.Sprawl.TargetDirs != 3 || s.Size.TargetDiffLines != 500 || s.Size.StopDiffLines != 1000 || len(s.RiskSurfaces) == 0 {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	l := s.Lines()
	if !strings.HasPrefix(l[0], "sprawl.target_files") || !strings.HasPrefix(l[1], "sprawl.stop_files") || !strings.HasPrefix(l[2], "sprawl.target_dirs") {
		t.Fatalf("sprawl must come first: %v", l)
	}
}

func TestStrictLoading(t *testing.T) {
	good := "schema: 1\nsprawl:\n  target_files: 10\n  stop_files: 15\n  target_dirs: 3\nsize:\n  target_diff_lines: 500\n  stop_diff_lines: 1000\nrisk_surfaces:\n  - x\n"
	if _, err := parse("t.yaml", []byte(good)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ yaml, want string }{
		"unknown key":   {good + "bogus: 1\n", "bogus"},
		"wrong type":    {strings.Replace(good, "target_files: 10", "target_files: many", 1), "sprawl.target_files must be an integer, got \"many\""},
		"wrong section": {strings.Replace(good, "sprawl:\n  target_files: 10\n  stop_files: 15\n  target_dirs: 3\n", "sprawl: 5\n", 1), "sprawl must be a mapping, got 5"},
		"fraction":      {strings.Replace(good, "target_files: 10", "target_files: 10.5", 1), "sprawl.target_files must be an integer, got 10.5"},
		"zero dirs":     {strings.Replace(good, "target_dirs: 3", "target_dirs: 0", 1), "sprawl.target_dirs"},
		"no diff":       {strings.Replace(good, "  target_diff_lines: 500\n", "  other: 1\n", 1), "other"},
		"no file stop":  {strings.Replace(good, "  stop_files: 15\n", "", 1), "sprawl.stop_files"},
		"no stop":       {strings.Replace(good, "  stop_diff_lines: 1000\n", "", 1), "size.stop_diff_lines"},
		"no risks":      {strings.Replace(good, "risk_surfaces:\n  - x\n", "", 1), "risk_surfaces"},
		"empty risks":   {strings.Replace(good, "  - x\n", "", 1), "risk_surfaces"},
		"newer schema":  {strings.Replace(good, "schema: 1", "schema: 99", 1), "schema 99"},
		"no schema":     {strings.Replace(good, "schema: 1\n", "", 1), "schema"},
	}
	for name, c := range cases {
		_, err := parse("t.yaml", []byte(c.yaml))
		if err == nil || !strings.Contains(err.Error(), "t.yaml") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want error naming t.yaml and %q, got %v", name, c.want, err)
		}
	}
}

func TestGuidanceStatesTheBudgets(t *testing.T) {
	s := Settings{RiskSurfaces: []string{"a/**", "b"}}
	s.Sprawl.TargetFiles, s.Sprawl.TargetDirs, s.Size.TargetDiffLines = 7, 3, 250
	s.Size.StopDiffLines = 600
	s.Sprawl.StopFiles = 9
	g := s.Guidance()
	for _, want := range []string{"at most 7 files in at most 3 directories", "about 250 changed lines", "Above 9 changed files or 600 changed lines, stop", "a/**, b"} {
		if !strings.Contains(g, want) {
			t.Errorf("guidance lacks %q:\n%s", want, g)
		}
	}
}

func TestSkillsSource(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if _, err := SkillsSource(); err == nil || !strings.Contains(err.Error(), "skills_source is not set") {
		t.Fatalf("no file: %v", err)
	}
	set := func(body string) {
		os.MkdirAll(filepath.Join(h, ".tacktic"), 0o755)
		os.WriteFile(filepath.Join(h, ".tacktic", "settings.yaml"), []byte(body), 0o644)
	}
	set("schema: 1\nskills_source: ~/mine\n")
	if got, err := SkillsSource(); err != nil || got != filepath.Join(h, "mine") {
		t.Fatalf("tilde: %q %v", got, err)
	}
	set("schema: 1\nskills_source: /abs/skills\n")
	if got, _ := SkillsSource(); got != "/abs/skills" {
		t.Fatalf("abs: %q", got)
	}
	set("schema: 1\nskills_source: rel/dir\n")
	if _, err := SkillsSource(); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("relative: %v", err)
	}
	set("schema: 1\nskils_source: /x\n")
	if _, err := SkillsSource(); err == nil {
		t.Fatal("unknown key accepted")
	}
	set("schema: 9\nskills_source: /x\n")
	if _, err := SkillsSource(); err == nil || !strings.Contains(err.Error(), "upgrade tacktic") {
		t.Fatalf("newer schema: %v", err)
	}
}
