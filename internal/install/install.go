// Package install registers Tacktic's plugin with Claude Code for the user.
//
// The plugin is written to ~/.tacktic/claude-plugin as a one-plugin local
// marketplace, then registered with Claude Code's own CLI, so Claude's
// settings are edited by Claude and other plugins are never touched.
package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/advt3/tacktic/internal/assets"
	"github.com/advt3/tacktic/internal/home"
)

// Runner runs another agent's own CLI command, such as `claude plugin install`.
// Every agent's install and update steps go through it.
type Runner interface {
	Run(name string, args ...string) error
	// Has reports whether the agent's CLI is on the PATH.
	Has(name string) bool
}

// ErrNotRegistered is returned by a Runner when an uninstall or remove names
// something that is already not registered.
var ErrNotRegistered = errors.New("not registered")

// ExecRunner runs the real binary named by the command.
type ExecRunner struct{}

func (ExecRunner) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (ExecRunner) Run(name string, args ...string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("the %s CLI was not found on PATH: install it first", name)
	}
	out, err := exec.Command(path, args...).CombinedOutput()
	if err != nil {
		removal := len(args) > 2 && (args[1] == "uninstall" || args[1] == "marketplace" && args[2] == "remove")
		if removal && (strings.Contains(string(out), "not found") || strings.Contains(string(out), "not installed")) {
			return fmt.Errorf("%s %v: %w\n%s", name, args, ErrNotRegistered, out)
		}
		return fmt.Errorf("%s %v failed: %w\n%s", name, args, err, out)
	}
	return nil
}

type record struct {
	Schema  int    `yaml:"schema"`
	Version string `yaml:"version"`
	Plugin  string `yaml:"plugin"`
}

func recordPath() (string, error) { return home.Path("install.yaml") }

func loadRecord() (*record, error) {
	p, err := recordPath()
	if err != nil {
		return nil, err
	}
	r := &record{}
	found, err := home.Load(p, r)
	if err != nil || !found {
		return nil, err
	}
	return r, nil
}

// Installed returns the installed version, or "" when not installed.
func Installed() (string, error) {
	r, err := loadRecord()
	if err != nil || r == nil {
		return "", err
	}
	return r.Version, nil
}

// Install registers the plugin at the given version. bin is the absolute path
// of the tacktic binary the skill will call. If anything fails, nothing is
// left behind.
func Install(c Runner, version, bin string) error {
	if err := c.Run("claude", "--version"); err != nil { // fail before writing anything
		return err
	}
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	old, err := loadRecord() // refuses a newer schema before any write
	if err != nil {
		return err
	}
	tree, err := assets.Render(version, bin)
	if err != nil {
		return err
	}
	dir, err := home.Path("claude-plugin")
	if err != nil {
		return err
	}
	staged, aside := dir+".new", dir+".old"
	os.RemoveAll(staged)
	os.RemoveAll(aside)
	if err := write(staged, tree); err != nil {
		os.RemoveAll(staged)
		return err
	}
	defer os.RemoveAll(staged)

	// The old install is kept aside, not deleted, until the new one is
	// registered, so a failed upgrade can put it back.
	hadOld := false
	if old != nil {
		if err := unregister(c); err != nil {
			return err
		}
		if err := os.Rename(dir, aside); err == nil {
			hadOld = true
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	rollback := func(cause error) error {
		unregister(c) // best effort; the original error is the one to report
		os.RemoveAll(dir)
		if !hadOld {
			return cause
		}
		if err := os.Rename(aside, dir); err != nil {
			return dropRecord(cause, err)
		}
		if err := register(c, dir); err != nil {
			unregister(c)
			return dropRecord(cause, err)
		}
		return cause // install.yaml still describes the restored old install
	}
	if err := os.RemoveAll(dir); err != nil {
		return rollback(err)
	}
	if err := os.Rename(staged, dir); err != nil {
		return rollback(err)
	}
	if err := register(c, dir); err != nil {
		return rollback(err)
	}
	p, err := recordPath()
	if err != nil {
		return rollback(err)
	}
	if err := home.Save(p, &record{Schema: home.SchemaVersion, Version: version, Plugin: assets.Plugin + "@" + assets.Marketplace}); err != nil {
		return rollback(err)
	}
	os.RemoveAll(aside)
	return nil
}

func register(c Runner, dir string) error {
	if err := c.Run("claude", "plugin", "marketplace", "add", dir); err != nil {
		return err
	}
	return c.Run("claude", "plugin", "install", assets.Plugin+"@"+assets.Marketplace)
}

// dropRecord is the last resort when the old install cannot be restored: the
// record is removed so it never claims an install that is not there.
func dropRecord(cause, restore error) error {
	if p, err := recordPath(); err == nil {
		os.Remove(p)
	}
	return fmt.Errorf("%w (restoring the previous install also failed: %v; run tacktic install again)", cause, restore)
}

func lock() (func(), error) {
	p, err := recordPath()
	if err != nil {
		return nil, err
	}
	return home.Lock(p)
}

// Uninstall removes Tacktic's registration and its install files. It leaves
// enrollment (~/.tacktic/projects.yaml) alone.
func Uninstall(c Runner) error {
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	r, err := loadRecord()
	if err != nil {
		return err
	}
	if r == nil {
		return errors.New("tacktic is not installed")
	}
	// "Already not registered" is fine; any other failure stops here with the
	// record kept, so running uninstall again can finish the job.
	if err := unregister(c); err != nil {
		return err
	}
	dir, err := home.Path("claude-plugin")
	if err != nil {
		return err
	}
	p, err := recordPath()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := removeVibe(); err != nil {
		return err
	}
	if err := removeAgy(c); err != nil {
		return err
	}
	return os.Remove(p)
}

// unregister removes the plugin and its marketplace. Something that is already
// not registered counts as done; any other error is returned, after both
// steps have been tried.
func unregister(c Runner) error {
	var first error
	for _, args := range [][]string{
		{"plugin", "uninstall", assets.Plugin + "@" + assets.Marketplace},
		{"plugin", "marketplace", "remove", assets.Marketplace},
	} {
		if err := c.Run("claude", args...); err != nil && !errors.Is(err, ErrNotRegistered) && first == nil {
			first = err
		}
	}
	return first
}

func write(root string, tree map[string][]byte) error {
	for rel, b := range tree {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

type skillsRecord struct {
	Schema int      `yaml:"schema"`
	Source string   `yaml:"source"`
	Skills []string `yaml:"skills"`
}

// UpdateSkills replaces the skills tacktic update packed earlier with the new
// ones (path under skills/ -> content), leaving the built-in skill alone. The
// swap is all or nothing: on any error the previous skills are back in place.
// Claude Code reads plugin files in new sessions, so nothing is re-registered.
func UpdateSkills(source string, names []string, files map[string][]byte) error {
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	r, err := loadRecord()
	if err != nil {
		return err
	}
	if r == nil {
		return errors.New("tacktic is not installed: run tacktic install first")
	}
	dir, err := home.Path("claude-plugin", "plugin", "skills")
	if err != nil {
		return err
	}
	rp, err := home.Path("skills.yaml")
	if err != nil {
		return err
	}
	var prev skillsRecord
	if _, err := home.Load(rp, &prev); err != nil {
		return err
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil && !slices.Contains(prev.Skills, n) {
			return fmt.Errorf("skill %q clashes with a skill that tacktic did not pack", n)
		}
	}
	staged, aside := dir+".new", dir+".old"
	os.RemoveAll(staged)
	os.RemoveAll(aside)
	defer os.RemoveAll(staged)
	if err := os.CopyFS(staged, os.DirFS(dir)); err != nil {
		return err
	}
	for _, n := range prev.Skills {
		if err := os.RemoveAll(filepath.Join(staged, n)); err != nil {
			return err
		}
	}
	if err := write(staged, files); err != nil {
		return err
	}
	if err := os.Rename(dir, aside); err != nil {
		return err
	}
	if err := os.Rename(staged, dir); err != nil {
		os.Rename(aside, dir)
		return err
	}
	if err := home.Save(rp, &skillsRecord{Schema: home.SchemaVersion, Source: source, Skills: names}); err != nil {
		os.RemoveAll(dir)
		os.Rename(aside, dir)
		return err
	}
	return os.RemoveAll(aside)
}
