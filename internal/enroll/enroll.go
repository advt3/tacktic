// Package enroll records which git repositories Tacktic is turned on for.
// Enrollment lives in ~/.tacktic/projects.yaml and never touches the repository.
package enroll

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/advt3/tacktic/internal/home"
)

// ErrNotRepo is returned when the directory is not inside a git repository.
var ErrNotRepo = errors.New("not inside a git repository: run this from a repository you want Tacktic to steer")

type file struct {
	Schema   int                 `yaml:"schema"`
	Projects map[string]struct{} `yaml:"projects"`
}

// Root returns the canonical root of the git repository containing dir. A
// linked worktree maps to the root of its main repository, so enrolling a
// repository covers its worktrees. Git decides what counts as a repository.
func Root(dir string) (string, error) {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if d, err = filepath.Abs(d); err != nil {
		return "", err
	}
	cmd := exec.Command("git", "-C", d, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return "", ErrNotRepo
	}
	if err != nil {
		return "", fmt.Errorf("cannot run git: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		return "", fmt.Errorf("unexpected output from git rev-parse: %q", out)
	}
	top, gitDir, common := lines[0], lines[1], lines[2]
	root := top
	if gitDir != common && filepath.Base(common) == ".git" { // linked worktree
		root = filepath.Dir(common)
	}
	return filepath.EvalSymlinks(root)
}

func lock() (func(), error) {
	p, err := home.Path("projects.yaml")
	if err != nil {
		return nil, err
	}
	return home.Lock(p)
}

func load() (string, *file, error) {
	p, err := home.Path("projects.yaml")
	if err != nil {
		return "", nil, err
	}
	f := &file{Schema: home.SchemaVersion}
	if _, err := home.Load(p, f); err != nil {
		return "", nil, err
	}
	if f.Projects == nil {
		f.Projects = map[string]struct{}{}
	}
	f.Schema = home.SchemaVersion
	return p, f, nil
}

// Enroll turns Tacktic on for the repository containing dir. It reports
// whether anything changed; a second call changes nothing.
func Enroll(dir string) (root string, changed bool, err error) {
	if root, err = Root(dir); err != nil {
		return "", false, err
	}
	unlock, err := lock()
	if err != nil {
		return "", false, err
	}
	defer unlock()
	p, f, err := load()
	if err != nil {
		return "", false, err
	}
	if _, ok := f.Projects[root]; ok {
		return root, false, nil
	}
	f.Projects[root] = struct{}{}
	return root, true, home.Save(p, f)
}

// Unenroll turns Tacktic off for the repository containing dir.
func Unenroll(dir string) (root string, changed bool, err error) {
	if root, err = Root(dir); err != nil {
		return "", false, err
	}
	unlock, err := lock()
	if err != nil {
		return "", false, err
	}
	defer unlock()
	p, f, err := load()
	if err != nil {
		return "", false, err
	}
	if _, ok := f.Projects[root]; !ok {
		return root, false, nil
	}
	delete(f.Projects, root)
	return root, true, home.Save(p, f)
}

// Enrolled reports whether dir is inside an enrolled repository. Outside any
// git repository it is simply false.
func Enrolled(dir string) (bool, error) {
	root, err := Root(dir)
	if errors.Is(err, ErrNotRepo) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, f, err := load()
	if err != nil {
		return false, err
	}
	_, ok := f.Projects[root]
	return ok, nil
}
