package assets

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/tacktic": "'/usr/bin/tacktic'",
		"/a b/tacktic":     "'/a b/tacktic'",
		"it's":             `'it'\''s'`,
	} {
		if got := ShellQuote(in); got != want {
			t.Errorf("ShellQuote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestRenderSubstitutesAndWritesManifests(t *testing.T) {
	out, err := Render("1.2.3", "/opt/my bin/tacktic")
	if err != nil {
		t.Fatal(err)
	}
	for p, b := range out {
		if strings.Contains(string(b), "{{") {
			t.Errorf("%s still has a placeholder", p)
		}
	}
	var mp struct {
		Name    string
		Plugins []struct{ Name, Source, Version string }
	}
	if err := json.Unmarshal(out[".claude-plugin/marketplace.json"], &mp); err != nil {
		t.Fatal(err)
	}
	if mp.Name != Marketplace || len(mp.Plugins) != 1 || mp.Plugins[0].Version != "1.2.3" || mp.Plugins[0].Source != "./plugin" {
		t.Fatalf("marketplace.json: %+v", mp)
	}
	var pj struct{ Name, Version string }
	if err := json.Unmarshal(out["plugin/.claude-plugin/plugin.json"], &pj); err != nil {
		t.Fatal(err)
	}
	if pj.Name != Plugin || pj.Version != "1.2.3" {
		t.Fatalf("plugin.json: %+v", pj)
	}
}
