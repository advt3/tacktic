package enroll

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir,
		"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
	return dir
}

func TestRootOutsideRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	if _, err := Root(t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("got %v, want ErrNotRepo", err)
	}
}

func TestRootFromSubdirectory(t *testing.T) {
	repo := newRepo(t)
	sub := filepath.Join(repo, "a", "b")
	os.MkdirAll(sub, 0o755)
	got, err := Root(sub)
	if err != nil || got != repo {
		t.Fatalf("got %q, %v; want %q", got, err, repo)
	}
}

func TestLinkedWorktreeMapsToMainRepo(t *testing.T) {
	repo := newRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, repo, "worktree", "add", "-q", "-b", "side", wt)
	got, err := Root(wt)
	if err != nil || got != repo {
		t.Fatalf("got %q, %v; want %q", got, err, repo)
	}
}

func TestEnrollUnenrollLifecycle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repo := newRepo(t)

	if on, err := Enrolled(repo); err != nil || on {
		t.Fatalf("before enroll: on=%v err=%v", on, err)
	}
	if _, changed, err := Enroll(repo); err != nil || !changed {
		t.Fatalf("first enroll: changed=%v err=%v", changed, err)
	}
	if _, changed, err := Enroll(repo); err != nil || changed {
		t.Fatalf("second enroll must change nothing: changed=%v err=%v", changed, err)
	}
	if on, err := Enrolled(filepath.Join(repo)); err != nil || !on {
		t.Fatalf("after enroll: on=%v err=%v", on, err)
	}
	if _, changed, err := Unenroll(repo); err != nil || !changed {
		t.Fatalf("unenroll: changed=%v err=%v", changed, err)
	}
	if _, changed, err := Unenroll(repo); err != nil || changed {
		t.Fatalf("second unenroll must change nothing: changed=%v err=%v", changed, err)
	}
	if on, _ := Enrolled(repo); on {
		t.Fatal("still enrolled after unenroll")
	}
}

func TestEnrolledOutsideRepoIsFalse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	if on, err := Enrolled(t.TempDir()); err != nil || on {
		t.Fatalf("on=%v err=%v", on, err)
	}
}

func TestEnrollFailsOnNewerSchema(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	os.MkdirAll(filepath.Join(h, ".tacktic"), 0o755)
	os.WriteFile(filepath.Join(h, ".tacktic", "projects.yaml"), []byte("schema: 99\n"), 0o644)
	if _, _, err := Enroll(newRepo(t)); err == nil {
		t.Fatal("expected an error for a newer schema")
	}
}
