package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/advt3/tacktic/internal/assets"
	"github.com/advt3/tacktic/internal/home"
	"github.com/advt3/tacktic/internal/hook"
)

// Vibe support: the Plain-packed skills live in ~/.tacktic/vibe-skills and one
// fragment in Vibe's read-only user layer (config.d) adds that folder to
// skill_paths. Vibe re-reads skill files on change. The hooks are a user plugin
// in Vibe's plugins/tacktic folder, which new sessions load. Nothing else in
// Vibe's config is touched.

// vibePath is a path in Vibe's home; VIBE_HOME decides, as it does for Vibe.
func vibePath(parts ...string) (string, error) {
	d := os.Getenv("VIBE_HOME")
	if d == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot find the home directory: %w", err)
		}
		d = filepath.Join(h, ".vibe")
	}
	return filepath.Join(append([]string{d}, parts...)...), nil
}

func vibeFragment() (string, error) { return vibePath("config.d", "tacktic.toml") }

func vibePlugin() (string, error) { return vibePath("plugins", assets.Plugin) }

// vibePluginFiles are the files of the Vibe plugin that carries the hooks.
func vibePluginFiles(version, bin string) (map[string][]byte, error) {
	manifest, err := json.MarshalIndent(map[string]any{
		"$schema":     "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
		"name":        assets.Plugin,
		"version":     version,
		"description": "Tacktic: the size check hooks.",
		"extensions":  map[string]any{"ai.mistral.vibe": map[string]int{"schemaVersion": 1}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"plugin.json":                append(manifest, '\n'),
		"ai.mistral.vibe/hooks.toml": hook.VibeConfig(bin),
	}, nil
}

// writeVibePlugin writes the hooks plugin and returns how to undo it.
func writeVibePlugin(version, bin string) (undo func(), err error) {
	dir, err := vibePlugin()
	if err != nil {
		return nil, err
	}
	files, err := vibePluginFiles(version, bin)
	if err != nil {
		return nil, err
	}
	prev := map[string][]byte{}
	for rel := range files {
		if b, err := os.ReadFile(filepath.Join(dir, rel)); err == nil {
			prev[rel] = b
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	undo = func() {
		if len(prev) == 0 {
			os.RemoveAll(dir)
			return
		}
		write(dir, prev)
	}
	if err := write(dir, files); err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}

// UpdateVibeSkills replaces ~/.tacktic/vibe-skills with files and writes the
// config.d fragment. It returns a finish to call once the rest of the update is
// known: finish(true) drops the old copy, finish(false) puts the previous
// state back. On any error here nothing has changed.
func UpdateVibeSkills(version, bin string, files map[string][]byte) (finish func(ok bool), err error) {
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
	dir, err := home.Path("vibe-skills")
	if err != nil {
		return nil, err
	}
	frag, err := vibeFragment()
	if err != nil {
		return nil, err
	}
	staged, aside := dir+".new", dir+".old"
	os.RemoveAll(staged)
	os.RemoveAll(aside)
	defer os.RemoveAll(staged)
	if err := write(staged, files); err != nil {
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
	prev, rerr := os.ReadFile(frag)
	body := fmt.Sprintf("# Written by tacktic (schema %d); removed by tacktic uninstall.\nskill_paths = [%s]\n", home.SchemaVersion, strconv.Quote(dir))
	if err := os.MkdirAll(filepath.Dir(frag), 0o755); err != nil {
		restore()
		return nil, err
	}
	if err := os.WriteFile(frag, []byte(body), 0o644); err != nil {
		restore()
		return nil, err
	}
	restoreFrag := func() {
		if rerr != nil {
			os.Remove(frag)
		} else {
			os.WriteFile(frag, prev, 0o644)
		}
	}
	undoPlugin, err := writeVibePlugin(version, bin)
	if err != nil {
		restore()
		restoreFrag()
		return nil, err
	}
	finish = func(ok bool) {
		if ok {
			os.RemoveAll(aside)
			return
		}
		restore()
		restoreFrag()
		undoPlugin()
	}
	return finish, nil
}

// removeVibe deletes only what tacktic wrote for Vibe: its skills folder, its
// plugin and its config.d fragment.
func removeVibe() error {
	dir, err := home.Path("vibe-skills")
	if err != nil {
		return err
	}
	frag, err := vibeFragment()
	if err != nil {
		return err
	}
	plugin, err := vibePlugin()
	if err != nil {
		return err
	}
	for _, d := range []string{dir, dir + ".old", dir + ".new", plugin} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	if err := os.Remove(frag); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
