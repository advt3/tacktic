package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/advt3/tacktic/internal/assets"
	"github.com/advt3/tacktic/internal/home"
	"github.com/advt3/tacktic/internal/hook"
)

// Antigravity support: Antigravity is Google's coding agent, started with the
// agy command. The Plain-packed skills are rendered as a plugin in
// ~/.tacktic/agy-plugin (plugin.json, hooks.json and skills/), checked with
// `agy plugin validate` and registered with `agy plugin install`. Antigravity
// installs a copy, so every update installs again. Antigravity's own settings
// and permission files are never edited.

const agyDir = "agy-plugin"

func agyTree(version, bin string, files map[string][]byte) (map[string][]byte, error) {
	manifest, err := json.MarshalIndent(map[string]string{
		"name":        assets.Plugin,
		"version":     version,
		"description": "Tacktic: budget and risk guidance for coding agents.",
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	tree := map[string][]byte{
		"plugin.json":     append(manifest, '\n'),
		"hooks.json":      hook.AntigravityConfig(bin),
		".tacktic-schema": fmt.Appendf(nil, "schema: %d\n", home.SchemaVersion),
	}
	for rel, b := range files {
		tree["skills/"+rel] = b
	}
	return tree, nil
}

// UpdateAgySkills renders ~/.tacktic/agy-plugin from files (the Plain skills),
// validates it and installs it into Antigravity. It returns a finish to call
// once the rest of the update is known: finish(true) drops the old copy,
// finish(false) puts the previous plugin back. On any error here nothing has
// changed.
func UpdateAgySkills(c Runner, version, bin string, files map[string][]byte) (finish func(ok bool), err error) {
	unlock, err := lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	r, err := loadRecord()
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errors.New("tacktic is not installed: run tacktic install first")
	}
	tree, err := agyTree(version, bin, files)
	if err != nil {
		return nil, err
	}
	dir, err := home.Path(agyDir)
	if err != nil {
		return nil, err
	}
	staged, aside := dir+".new", dir+".old"
	os.RemoveAll(staged)
	os.RemoveAll(aside)
	defer os.RemoveAll(staged)
	if err := write(staged, tree); err != nil {
		return nil, err
	}
	hadOld := true
	if err := os.Rename(dir, aside); errors.Is(err, os.ErrNotExist) {
		hadOld = false
	} else if err != nil {
		return nil, err
	}
	restore := func() {
		os.RemoveAll(dir)
		if hadOld {
			os.Rename(aside, dir)
		}
	}
	if err := os.Rename(staged, dir); err != nil {
		restore()
		return nil, err
	}
	// Antigravity restores its own copy when its install fails, so a failed
	// step only needs the rendered folder put back.
	if err := c.Run("agy", "plugin", "validate", dir); err != nil {
		restore()
		return nil, err
	}
	if err := c.Run("agy", "plugin", "install", dir); err != nil {
		restore()
		return nil, err
	}
	finish = func(ok bool) {
		if ok {
			os.RemoveAll(aside)
			return
		}
		restore()
		if hadOld {
			c.Run("agy", "plugin", "install", dir)
		} else {
			c.Run("agy", "plugin", "uninstall", assets.Plugin)
		}
	}
	return finish, nil
}

// removeAgy removes the Tacktic plugin from Antigravity, and only that one,
// when tacktic put it there, then deletes its rendered folder.
func removeAgy(c Runner) error {
	dir, err := home.Path(agyDir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err == nil && c.Has("agy") {
		if err := c.Run("agy", "plugin", "uninstall", assets.Plugin); err != nil && !errors.Is(err, ErrNotRegistered) {
			return err
		}
	}
	for _, d := range []string{dir, dir + ".old", dir + ".new"} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	return nil
}
