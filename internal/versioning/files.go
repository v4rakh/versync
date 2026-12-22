package versioning

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ConfigFile is the default path of the configuration file.
const ConfigFile = ".versync.yaml"

const tempSuffix = ".versync.tmp"

// Config is the content of the configuration file.
type Config struct {
	// Type names the scheme, such as semver.
	Type      string
	Scheme    Scheme
	Locations []Location
}

// Location is the line in a file that holds the version. Pattern matches exactly one line of the file, and its only
// capture group is the version.
type Location struct {
	Path    string
	Pattern *regexp.Regexp
}

type config struct {
	Type  string `yaml:"type"`
	Files []struct {
		Path    string `yaml:"path"`
		Pattern string `yaml:"pattern"`
	} `yaml:"files"`
}

// LoadConfig reads the configuration file at path. The paths it lists are relative to its directory.
func LoadConfig(path string) (Config, error) {
	var b []byte
	err := withRoot(filepath.Dir(path), func(root *os.Root) error {
		var err error
		b, err = root.ReadFile(filepath.Base(path))
		return err
	})
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var c config
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	scheme, ok := schemes[c.Type]
	if !ok {
		return Config{}, fmt.Errorf("%s: type %q is unknown, want one of %s", path, c.Type, schemeNames())
	}
	if len(c.Files) == 0 {
		return Config{}, fmt.Errorf("%s: no files configured", path)
	}
	locs := make([]Location, 0, len(c.Files))
	for i, f := range c.Files {
		if f.Path == "" || f.Pattern == "" {
			return Config{}, fmt.Errorf("%s: files[%d] needs a path and a pattern", path, i)
		}
		re, err := regexp.Compile(f.Pattern)
		if err != nil {
			return Config{}, fmt.Errorf("%s: files[%d]: %w", path, i, err)
		}
		if re.NumSubexp() != 1 {
			return Config{}, fmt.Errorf("%s: files[%d]: pattern needs exactly one capture group, has %d", path, i, re.NumSubexp())
		}
		// Clean, so that one file spelled two ways, such as a.txt and ./a.txt, is read and written once.
		locs = append(locs, Location{Path: filepath.Clean(f.Path), Pattern: re})
	}
	return Config{Type: c.Type, Scheme: scheme, Locations: locs}, nil
}

type match struct {
	path       string
	line       int
	start, end int
	value      string
}

// Current returns the version all locations hold, or an error if they differ or it is not a version of the scheme.
// Paths that leave dir are refused.
func Current(dir string, c Config) (string, error) {
	var v string
	err := withRoot(dir, func(root *os.Root) error {
		var err error
		v, err = current(root, c)
		return err
	})
	return v, err
}

// Set writes the version to all locations and leaves the rest of each file untouched. Each file is replaced
// atomically, and no file is replaced before all of them are written. Paths that leave dir are refused.
func Set(dir string, c Config, v string) error {
	return withRoot(dir, func(root *os.Root) error {
		return set(root, c, v)
	})
}

// withRoot runs f on dir opened as a root, which refuses paths that leave dir.
func withRoot(dir string, f func(*os.Root) error) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return f(root)
}

func set(root *os.Root, c Config, v string) error {
	files, err := read(root, c.Locations)
	if err != nil {
		return err
	}
	matches, err := matchAll(files, c.Locations)
	if err != nil {
		return err
	}
	for _, m := range matches {
		line := files[m.path][m.line]
		files[m.path][m.line] = line[:m.start] + v + line[m.end:]
	}
	got, err := versionOf(files, c)
	if err != nil {
		return fmt.Errorf("files with %s would not be readable, nothing written: %w", v, err)
	}
	if got != v {
		return fmt.Errorf("files with %s would read back as %s, nothing written", v, got)
	}
	return replace(root, files)
}

func current(root *os.Root, c Config) (string, error) {
	files, err := read(root, c.Locations)
	if err != nil {
		return "", err
	}
	return versionOf(files, c)
}

func versionOf(files map[string][]string, c Config) (string, error) {
	matches, err := matchAll(files, c.Locations)
	if err != nil {
		return "", err
	}
	v, err := agreed(matches)
	if err != nil {
		return "", err
	}
	if err := c.Scheme.Validate(v); err != nil {
		return "", fmt.Errorf("%s: %w", c.Type, err)
	}
	return v, nil
}

func read(root *os.Root, locs []Location) (map[string][]string, error) {
	files := make(map[string][]string)
	for _, l := range locs {
		if _, ok := files[l.Path]; ok {
			continue
		}
		b, err := root.ReadFile(l.Path)
		if err != nil {
			return nil, fmt.Errorf("read version: %w", err)
		}
		files[l.Path] = strings.SplitAfter(string(b), "\n")
	}
	return files, nil
}

func matchAll(files map[string][]string, locs []Location) ([]match, error) {
	matches := make([]match, 0, len(locs))
	taken := make(map[string]bool)
	for _, l := range locs {
		var found []match
		for i, line := range files[l.Path] {
			idx := l.Pattern.FindStringSubmatchIndex(strings.TrimRight(line, "\r\n"))
			if idx == nil || idx[2] < 0 {
				continue
			}
			found = append(found, match{path: l.Path, line: i, start: idx[2], end: idx[3], value: line[idx[2]:idx[3]]})
		}
		if len(found) != 1 {
			return nil, fmt.Errorf("%s: pattern %q matches %d lines, want 1", l.Path, l.Pattern, len(found))
		}
		key := fmt.Sprintf("%s:%d", l.Path, found[0].line)
		if taken[key] {
			return nil, fmt.Errorf("%s: line %d is matched by two patterns", l.Path, found[0].line+1)
		}
		taken[key] = true
		matches = append(matches, found[0])
	}
	return matches, nil
}

func agreed(matches []match) (string, error) {
	for _, m := range matches[1:] {
		if m.value != matches[0].value {
			found := make([]string, 0, len(matches))
			for _, m := range matches {
				found = append(found, fmt.Sprintf("%s:%d %s", m.path, m.line+1, m.value))
			}
			return "", fmt.Errorf("versions differ: %s", strings.Join(found, ", "))
		}
	}
	return matches[0].value, nil
}

// replace writes each file's new content to a temporary file next to it and renames all of them over the originals
// once every temporary file is written, so no file is ever left half-written. Temporary files are removed on failure.
func replace(root *os.Root, files map[string][]string) error {
	temps := make(map[string]string, len(files))
	fail := func(err error) error {
		for _, tmp := range temps {
			if rmErr := root.Remove(tmp); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				err = errors.Join(err, rmErr)
			}
		}
		return err
	}
	for path, lines := range files {
		info, err := root.Lstat(path)
		if err != nil {
			return fail(fmt.Errorf("write version: %w", err))
		}
		if !info.Mode().IsRegular() {
			return fail(fmt.Errorf("write version: %s is not a regular file", path))
		}
		tmp := path + tempSuffix
		temps[path] = tmp
		if err := writeTemp(root, tmp, []byte(strings.Join(lines, "")), info.Mode().Perm()); err != nil {
			return fail(err)
		}
	}
	for path, tmp := range temps {
		if err := root.Rename(tmp, path); err != nil {
			return fail(fmt.Errorf("write version: %w", err))
		}
	}
	return nil
}

func writeTemp(root *os.Root, path string, data []byte, perm fs.FileMode) error {
	f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("write version: %w", err)
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = root.Chmod(path, perm)
	}
	if err != nil {
		return fmt.Errorf("write version: %w", err)
	}
	return nil
}
