package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/advt3/tacktic/internal/home"
)

// Vibe support: the Plain-packed skills live in ~/.tacktic/vibe-skills and one
// fragment in Vibe's read-only user layer (config.d) adds that folder to
// skill_paths. Vibe re-reads skill files on change, so an update only
// rewrites the folder. Nothing else in Vibe's config is touched.

// vibeFragment is the path of Tacktic's config.d file; VIBE_HOME decides, as it does for Vibe.
func vibeFragment() (string, error) {
	d := os.Getenv("VIBE_HOME")
	if d == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot find the home directory: %w", err)
		}
		d = filepath.Join(h, ".vibe")
	}
	return filepath.Join(d, "config.d", "tacktic.toml"), nil
}

// UpdateVibeSkills replaces ~/.tacktic/vibe-skills with files and writes the
// config.d fragment. It returns a finish to call once the rest of the update is
// known: finish(true) drops the old copy, finish(false) puts the previous
// state back. On any error here nothing has changed.
func UpdateVibeSkills(files map[string][]byte) (finish func(ok bool), err error) {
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
	finish = func(ok bool) {
		if ok {
			os.RemoveAll(aside)
			return
		}
		restore()
		if rerr != nil {
			os.Remove(frag)
		} else {
			os.WriteFile(frag, prev, 0o644)
		}
	}
	return finish, nil
}

// removeVibe deletes only what tacktic wrote for Vibe: its skills folder and
// its config.d fragment.
func removeVibe() error {
	dir, err := home.Path("vibe-skills")
	if err != nil {
		return err
	}
	frag, err := vibeFragment()
	if err != nil {
		return err
	}
	for _, d := range []string{dir, dir + ".old", dir + ".new"} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	if err := os.Remove(frag); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
