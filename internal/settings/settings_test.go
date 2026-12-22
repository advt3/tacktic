package settings

import (
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	s, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if s.Sprawl.TargetFiles != 8 || s.Sprawl.TargetDirs != 3 || s.Size.TargetDiffLines != 500 || len(s.RiskSurfaces) == 0 {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	l := s.Lines()
	if !strings.HasPrefix(l[0], "sprawl.target_files") || !strings.HasPrefix(l[1], "sprawl.target_dirs") {
		t.Fatalf("sprawl must come first: %v", l)
	}
}

func TestStrictLoading(t *testing.T) {
	good := "schema: 1\nsprawl:\n  target_files: 8\n  target_dirs: 3\nsize:\n  target_diff_lines: 500\n"
	if _, err := parse("t.yaml", []byte(good)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ yaml, want string }{
		"unknown key":  {good + "bogus: 1\n", "bogus"},
		"wrong type":   {strings.Replace(good, "target_files: 8", "target_files: many", 1), "line 3"},
		"newer schema": {strings.Replace(good, "schema: 1", "schema: 99", 1), "schema 99"},
		"no schema":    {strings.Replace(good, "schema: 1\n", "", 1), "schema"},
	}
	for name, c := range cases {
		_, err := parse("t.yaml", []byte(c.yaml))
		if err == nil || !strings.Contains(err.Error(), "t.yaml") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want error naming t.yaml and %q, got %v", name, c.want, err)
		}
	}
}
