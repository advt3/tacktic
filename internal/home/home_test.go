package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type doc struct {
	Schema int      `yaml:"schema"`
	Name   string   `yaml:"name"`
	Count  int      `yaml:"count"`
	Tags   []string `yaml:"tags"`
	Nested struct {
		On bool `yaml:"on"`
	} `yaml:"nested"`
}

func TestPathUnderHome(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	p, err := Path("a", "b.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(h, ".tacktic", "a", "b.yaml"); p != want {
		t.Fatalf("got %s, want %s", p, want)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "d.yaml")
	in := doc{Schema: SchemaVersion, Name: "x", Count: 3, Tags: []string{"a", "b"}}
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	var out doc
	found, err := Load(p, &out)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if out.Name != "x" || out.Count != 3 || len(out.Tags) != 2 {
		t.Fatalf("round trip lost data: %+v", out)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func TestLoadMissingFileIsNotAnError(t *testing.T) {
	d := doc{Name: "keep"}
	found, err := Load(filepath.Join(t.TempDir(), "none.yaml"), &d)
	if err != nil || found || d.Name != "keep" {
		t.Fatalf("found=%v err=%v doc=%+v", found, err, d)
	}
}

func TestDecodeErrors(t *testing.T) {
	cases := []struct{ name, yaml, want string }{
		{"newer schema", "schema: 99\n", "upgrade tacktic"},
		{"unknown key", "schema: 1\nbogus: 1\n", "bogus"},
		{"not yaml", "schema: [1\n", "not valid YAML"},
		{"wrong int", "schema: 1\ncount: many\n", `count must be an integer, got "many"`},
		{"unplaceable keeps original text", "schema: 1\nname: [a]\n", "cannot unmarshal !!seq"},
		{"wrong bool nested", "schema: 1\nnested:\n  on: maybe\n", "nested.on must be true or false"},
		{"wrong list", "schema: 1\ntags: nope\n", "tags must be a list"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Decode("f.yaml", []byte(c.yaml), &doc{})
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "f.yaml") {
				t.Fatalf("got %v, want it to name f.yaml and contain %q", err, c.want)
			}
		})
	}
}

func TestLoadRejectsBadFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.yaml")
	os.WriteFile(p, []byte("schema: 2\n"), 0o644)
	if found, err := Load(p, &doc{}); err == nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestLockExcludesSecondHolder(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.yaml")
	unlock, err := Lock(p)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan struct{})
	go func() {
		u, err := Lock(p)
		if err == nil {
			u()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("second lock was granted while the first was held")
	default:
	}
	unlock()
	<-got
}
