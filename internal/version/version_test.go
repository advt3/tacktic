package version_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// The binary must carry the semver and UTC timestamp set through -ldflags.
func TestLdflagsSetVersion(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "tacktic")
	pkg := "github.com/advt3/tacktic/internal/version"
	build := exec.Command("go", "build", "-ldflags", "-X "+pkg+".Number=0.1.0 -X "+pkg+".Built=20261222T0704Z", "-o", bin, "github.com/advt3/tacktic/cmd/tacktic")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "0.1.0+20261222T0704Z\n" {
		t.Fatalf("got %q", out)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+\+\d{8}T\d{4}Z\n$`).Match(out) {
		t.Fatalf("not semver+timestamp: %q", out)
	}
}
