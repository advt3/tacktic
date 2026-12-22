// Package home locates Tacktic's user-scope files and reads and writes them
// safely. Tacktic writes only under ~/.tacktic (plus Claude Code's own
// registration, through the claude CLI), never into a repository.
package home

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"gopkg.in/yaml.v3"
)

// SchemaVersion is the schema of every YAML file Tacktic writes.
const SchemaVersion = 1

// Dir returns ~/.tacktic. HOME decides, so tests can point it at a temp dir.
func Dir() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot find the home directory: %w", err)
	}
	return filepath.Join(h, ".tacktic"), nil
}

// Path returns a file or directory under ~/.tacktic.
func Path(elem ...string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{d}, elem...)...), nil
}

// Load reads a YAML file into doc, which must carry a top-level "schema" key.
// A missing file is not an error: found is false and doc is untouched.
// A file with a newer schema than this binary understands is an error.
func Load(path string, doc any) (found bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := Decode(path, b, doc); err != nil {
		return false, err
	}
	return true, nil
}

// Decode parses YAML bytes strictly into doc: unknown keys, wrong types and a
// schema newer than this binary understands are errors that name the file (name).
func Decode(name string, b []byte, doc any) error {
	var head struct {
		Schema int `yaml:"schema"`
	}
	if err := yaml.Unmarshal(b, &head); err != nil {
		return fmt.Errorf("%s is not valid YAML: %w", name, err)
	}
	if head.Schema > SchemaVersion {
		return fmt.Errorf("%s has schema %d but this tacktic understands up to %d: upgrade tacktic", name, head.Schema, SchemaVersion)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(doc); err != nil {
		return fmt.Errorf("%s is invalid: %w", name, err)
	}
	return nil
}

// Save writes doc as YAML atomically (temp file in the same directory, then rename).
func Save(path string, doc any) error {
	b, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Lock takes an exclusive advisory lock (flock on path+".lock") and returns the
// function that releases it. Hold it around load, change and save of the file.
func Lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
