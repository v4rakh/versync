package versioning_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"git.myservermanager.com/varakh/versync/internal/versioning"
)

const chart = "apiVersion: v2\nname: app\nversion: 1.2.3\nappVersion: \"1.2.3\"\n"

const chartConfig = `type: semver
files:
  - path: Chart.yaml
    pattern: '^version: (\S+)$'
  - path: Chart.yaml
    pattern: '^appVersion: "([^"]+)"$'
`

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		wantErr string
	}{
		{name: "valid", config: chartConfig},
		{name: "missing", config: "-", wantErr: "no such file"},
		{name: "empty", config: "", wantErr: "EOF"},
		{name: "missing type", config: "files:\n  - path: a\n    pattern: 'x(y)'\n", wantErr: `type "" is unknown, want one of semver`},
		{name: "unknown type", config: "type: calver\nfiles:\n  - path: a\n    pattern: 'x(y)'\n", wantErr: `type "calver" is unknown, want one of semver`},
		{name: "no files", config: "type: semver\nfiles: []\n", wantErr: "no files configured"},
		{name: "unknown field", config: "type: semver\nfiles:\n  - path: a\n    patern: 'x(y)'\n", wantErr: "not found"},
		{name: "missing pattern", config: "type: semver\nfiles:\n  - path: a\n", wantErr: "needs a path and a pattern"},
		{name: "missing path", config: "type: semver\nfiles:\n  - pattern: 'x(y)'\n", wantErr: "needs a path and a pattern"},
		{name: "invalid pattern", config: "type: semver\nfiles:\n  - path: a\n    pattern: 'x(y'\n", wantErr: "missing closing )"},
		{name: "no group", config: "type: semver\nfiles:\n  - path: a\n    pattern: 'xy'\n", wantErr: "exactly one capture group, has 0"},
		{name: "two groups", config: "type: semver\nfiles:\n  - path: a\n    pattern: '(x)(y)'\n", wantErr: "exactly one capture group, has 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.config != "-" {
				writeFile(t, filepath.Join(dir, versioning.ConfigFile), tt.config)
			}
			c, err := versioning.LoadConfig(filepath.Join(dir, versioning.ConfigFile))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadConfig() error = %v", err)
				}
				if c.Type != "semver" || len(c.Locations) != 2 {
					t.Errorf("LoadConfig() = type %q with %d locations, want semver with 2", c.Type, len(c.Locations))
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("LoadConfig() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestCurrent(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		config  string
		want    string
		wantErr string
	}{
		{name: "two locations in one file", files: map[string]string{"Chart.yaml": chart}, config: chartConfig, want: "1.2.3"},
		{
			name:   "crlf line endings",
			files:  map[string]string{"Chart.yaml": strings.ReplaceAll(chart, "\n", "\r\n")},
			config: chartConfig,
			want:   "1.2.3",
		},
		{
			name:    "versions differ",
			files:   map[string]string{"Chart.yaml": strings.Replace(chart, `appVersion: "1.2.3"`, `appVersion: "1.2.4"`, 1)},
			config:  chartConfig,
			wantErr: "versions differ: Chart.yaml:3 1.2.3, Chart.yaml:4 1.2.4",
		},
		{
			name:    "no match",
			files:   map[string]string{"Chart.yaml": "name: app\n"},
			config:  chartConfig,
			wantErr: "matches 0 lines, want 1",
		},
		{
			name:    "several matches",
			files:   map[string]string{"Chart.yaml": chart + "version: 1.2.3\n"},
			config:  chartConfig,
			wantErr: "matches 2 lines, want 1",
		},
		{
			name:    "same line twice",
			files:   map[string]string{"Chart.yaml": chart},
			config:  "type: semver\nfiles:\n  - path: Chart.yaml\n    pattern: '^version: (\\S+)$'\n  - path: ./Chart.yaml\n    pattern: '^version: ([\\d.]+)$'\n",
			wantErr: "line 3 is matched by two patterns",
		},
		{
			name:    "not a version",
			files:   map[string]string{"Chart.yaml": strings.ReplaceAll(chart, "1.2.3", "v1.2.3")},
			config:  chartConfig,
			wantErr: `"v1.2.3" is not a version`,
		},
		{name: "missing file", files: map[string]string{}, config: chartConfig, wantErr: "no such file"},
		{
			name:    "path outside the repository",
			files:   map[string]string{},
			config:  "type: semver\nfiles:\n  - path: ../Chart.yaml\n    pattern: '^version: (\\S+)$'\n",
			wantErr: "path escapes from parent",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, c := setupFiles(t, tt.files, tt.config)
			got, err := versioning.Current(dir, c)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Current() error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Current() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Current() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSetKeepsTheRestOfEachFile(t *testing.T) {
	gofile := "package meta\n\nconst (\n\tName    = \"app\"\n\tVersion = \"1.2.3\"\n)\n"
	pkg := "{\n\t\"name\": \"app\",\n\t\"version\": \"1.2.3\",\n\t\"private\": true\n}\n"
	config := strings.Replace(chartConfig, "path: Chart.yaml", "path: ./Chart.yaml", 1) + `  - path: pkg.go
    pattern: '^\s*Version\s*=\s*"([^"]+)"$'
  - path: package.json
    pattern: '^\s*"version": "([^"]+)",$'
`
	dir, c := setupFiles(t, map[string]string{
		"Chart.yaml":   strings.ReplaceAll(chart, "\n", "\r\n"),
		"pkg.go":       gofile,
		"package.json": pkg,
	}, config)

	if err := versioning.Set(dir, c, "1.10.0"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	want := map[string]string{
		"Chart.yaml":   strings.ReplaceAll(strings.ReplaceAll(chart, "1.2.3", "1.10.0"), "\n", "\r\n"),
		"pkg.go":       strings.ReplaceAll(gofile, "1.2.3", "1.10.0"),
		"package.json": strings.ReplaceAll(pkg, "1.2.3", "1.10.0"),
	}
	for name, content := range want {
		if got := readFile(t, filepath.Join(dir, name)); got != content {
			t.Errorf("%s =\n%q\nwant\n%q", name, got, content)
		}
	}
}

func TestSetWritesNothingItCannotReadBack(t *testing.T) {
	tests := []struct {
		name    string
		content string
		pattern string
		version string
		wantErr string
	}{
		{
			name:    "pattern only matches the old major version",
			content: "version: 1.2.3\n",
			pattern: `^version: (1\.\S+)$`,
			version: "2.0.0",
			wantErr: "files with 2.0.0 would not be readable, nothing written",
		},
		{
			name:    "pattern captures less of the new version",
			content: "version: 1.2.9\n",
			pattern: `^version: (\d+\.\d+\.\d)\d*$`,
			version: "1.2.10",
			wantErr: "files with 1.2.10 would read back as 1.2.1, nothing written",
		},
		{
			name:    "pattern matches nothing",
			content: "name: app\n",
			pattern: `^version: (\S+)$`,
			version: "1.2.4",
			wantErr: "matches 0 lines",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := "type: semver\nfiles:\n  - path: a.yaml\n    pattern: '" + tt.pattern + "'\n"
			dir, c := setupFiles(t, map[string]string{"a.yaml": tt.content}, config)

			err := versioning.Set(dir, c, tt.version)

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Set() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if got := readFile(t, filepath.Join(dir, "a.yaml")); got != tt.content {
				t.Errorf("a.yaml = %q, want it unchanged", got)
			}
			assertNoTemporaryFiles(t, dir)
		})
	}
}

func TestCurrentRefusesMissingDirectory(t *testing.T) {
	c := versioning.Config{Locations: []versioning.Location{{Path: "a", Pattern: regexp.MustCompile(`(x)`)}}}
	if _, err := versioning.Current(filepath.Join(t.TempDir(), "missing"), c); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("Current() error = %v, want no such file", err)
	}
}

func TestSetRefusesMissingFile(t *testing.T) {
	c := versioning.Config{Locations: []versioning.Location{{Path: "a", Pattern: regexp.MustCompile(`(x)`)}}}
	if err := versioning.Set(t.TempDir(), c, "0.0.0"); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("Set() error = %v, want no such file", err)
	}
}

func TestSetKeepsFileModesAndLeavesNoTemporaryFiles(t *testing.T) {
	config := "type: semver\nfiles:\n  - path: a.txt\n    pattern: '^v(.+)$'\n  - path: b.txt\n    pattern: '^v(.+)$'\n"
	dir, c := setupFiles(t, map[string]string{"a.txt": "v1.0.0\n", "b.txt": "v1.0.0\n"}, config)
	chmod(t, filepath.Join(dir, "a.txt"), 0o600)
	chmod(t, filepath.Join(dir, "b.txt"), 0o664)

	if err := versioning.Set(dir, c, "1.0.1"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	for name, want := range map[string]os.FileMode{"a.txt": 0o600, "b.txt": 0o664} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %v, want %v", name, got, want)
		}
	}
	assertNoTemporaryFiles(t, dir)
}

func TestSetRefusesSymlinks(t *testing.T) {
	dir, c := setupFiles(t, map[string]string{"real.yaml": chart}, chartConfig)
	if err := os.Symlink("real.yaml", filepath.Join(dir, "Chart.yaml")); err != nil {
		t.Fatal(err)
	}

	err := versioning.Set(dir, c, "1.2.4")

	if err == nil || !strings.Contains(err.Error(), "Chart.yaml is not a regular file") {
		t.Fatalf("Set() error = %v, want it to refuse the symlink", err)
	}
	if got := readFile(t, filepath.Join(dir, "real.yaml")); got != chart {
		t.Errorf("symlink target changed to %q", got)
	}
	assertNoTemporaryFiles(t, dir)
}

func TestSetReplacesNoFileWhenOneCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	config := "type: semver\nfiles:\n  - path: a.txt\n    pattern: '^v(.+)$'\n  - path: locked/b.txt\n    pattern: '^v(.+)$'\n"
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "v1.0.0\n")
	writeFile(t, filepath.Join(locked, "b.txt"), "v1.0.0\n")
	writeFile(t, filepath.Join(dir, versioning.ConfigFile), config)
	c, err := versioning.LoadConfig(filepath.Join(dir, versioning.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	chmod(t, locked, 0o555)
	t.Cleanup(func() { chmod(t, locked, 0o755) })

	err = versioning.Set(dir, c, "1.0.1")

	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("Set() error = %v, want permission denied", err)
	}
	for _, path := range []string{filepath.Join(dir, "a.txt"), filepath.Join(locked, "b.txt")} {
		if got := readFile(t, path); got != "v1.0.0\n" {
			t.Errorf("%s = %q, want it unchanged", path, got)
		}
	}
	assertNoTemporaryFiles(t, dir)
}

func assertNoTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".versync.tmp") {
			t.Errorf("temporary file left: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func setupFiles(t *testing.T, files map[string]string, config string) (string, versioning.Config) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	writeFile(t, filepath.Join(dir, versioning.ConfigFile), config)
	c, err := versioning.LoadConfig(filepath.Join(dir, versioning.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	return dir, c
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
