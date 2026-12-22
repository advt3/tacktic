package cli

import (
	"flag"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite docs/usage.md")

const usagePath = "../../docs/usage.md"

func TestUsageDocIsCurrent(t *testing.T) {
	want, err := Usage()
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(usagePath, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(usagePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("docs/usage.md is stale: run task docs")
	}
}
