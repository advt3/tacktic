// Package install registers Tacktic's plugin with Claude Code for the user.
//
// The plugin is written to ~/.tacktic/claude-plugin as a one-plugin local
// marketplace, then registered with Claude Code's own CLI, so Claude's
// settings are edited by Claude and other plugins are never touched.
package install

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/advt3/tacktic/internal/assets"
	"github.com/advt3/tacktic/internal/home"
)

// Claude runs a `claude` CLI command.
type Claude interface {
	Run(args ...string) error
}

// ExecClaude runs the real claude binary.
type ExecClaude struct{}

func (ExecClaude) Run(args ...string) error {
	path, err := exec.LookPath("claude")
	if err != nil {
		return errors.New("the claude CLI was not found on PATH: install Claude Code first")
	}
	out, err := exec.Command(path, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("claude %v failed: %w\n%s", args, err, out)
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
func Install(c Claude, version, bin string) error {
	if err := c.Run("--version"); err != nil { // fail before writing anything
		return err
	}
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
	staged := dir + ".new"
	os.RemoveAll(staged)
	if err := write(staged, tree); err != nil {
		os.RemoveAll(staged)
		return err
	}
	defer os.RemoveAll(staged)

	if old != nil { // replace the old version cleanly
		if err := unregister(c); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Rename(staged, dir); err != nil {
		return err
	}
	fail := func(err error) error {
		unregister(c) // best effort; the original error is the one to report
		os.RemoveAll(dir)
		return err
	}
	if err := c.Run("plugin", "marketplace", "add", dir); err != nil {
		return fail(err)
	}
	if err := c.Run("plugin", "install", assets.Plugin+"@"+assets.Marketplace); err != nil {
		return fail(err)
	}
	p, err := recordPath()
	if err != nil {
		return fail(err)
	}
	if err := home.Save(p, &record{Schema: home.SchemaVersion, Version: version, Plugin: assets.Plugin + "@" + assets.Marketplace}); err != nil {
		return fail(err)
	}
	return nil
}

// Uninstall removes Tacktic's registration and its install files. It leaves
// enrollment (~/.tacktic/projects.yaml) alone.
func Uninstall(c Claude) error {
	r, err := loadRecord()
	if err != nil {
		return err
	}
	if r == nil {
		return errors.New("tacktic is not installed")
	}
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
	return os.Remove(p)
}

func unregister(c Claude) error {
	if err := c.Run("plugin", "uninstall", assets.Plugin+"@"+assets.Marketplace); err != nil {
		return err
	}
	return c.Run("plugin", "marketplace", "remove", assets.Marketplace)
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
