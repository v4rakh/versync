package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"git.myservermanager.com/varakh/versync/internal/meta"
)

const config = `type: semver
files:
  - path: Chart.yaml
    pattern: '^version: (\S+)$'
  - path: Chart.yaml
    pattern: '^appVersion: "([^"]+)"$'
`

func TestRun(t *testing.T) {
	tests := []struct {
		args       []string
		chart      string
		wantCode   int
		wantStdout string
		wantStderr string
		wantChart  string
	}{
		{args: []string{"check"}, chart: "1.2.3", wantStdout: "1.2.3\n", wantChart: "1.2.3"},
		{args: []string{"bump", "patch"}, chart: "1.2.3", wantStdout: "1.2.4\n", wantChart: "1.2.4"},
		{args: []string{"bump", "minor"}, chart: "1.2.3", wantStdout: "1.3.0\n", wantChart: "1.3.0"},
		{args: []string{"bump", "major"}, chart: "1.2.3", wantStdout: "2.0.0\n", wantChart: "2.0.0"},
		{args: []string{"check"}, chart: "1.2", wantCode: 1, wantStderr: `"1.2" is not a version`, wantChart: "1.2"},
		{args: nil, chart: "1.2.3", wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{args: []string{"check", "extra"}, chart: "1.2.3", wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{args: []string{"bump"}, chart: "1.2.3", wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{args: []string{"bump", "build"}, chart: "1.2.3", wantCode: 2, wantStderr: `semver has no step "build", want one of patch, minor, major`, wantChart: "1.2.3"},
		{args: []string{"bump", ""}, chart: "1.2.3", wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{args: []string{"bump", "major"}, chart: "9223372036854775807.0.0", wantCode: 1, wantStderr: "major number cannot be raised further", wantChart: "9223372036854775807.0.0"},
		{args: []string{"check"}, chart: "1.2.3-SNAPSHOT", wantStdout: "1.2.3-SNAPSHOT\n", wantChart: "1.2.3-SNAPSHOT"},
		{args: []string{"bump", "minor"}, chart: "1.2.3-SNAPSHOT", wantStdout: "1.3.0-SNAPSHOT\n", wantChart: "1.3.0-SNAPSHOT"},
		{args: []string{"qualify", "BETA"}, chart: "1.2.3", wantStdout: "1.2.3-BETA\n", wantChart: "1.2.3-BETA"},
		{args: []string{"qualify", "rc.1"}, chart: "1.2.3-BETA", wantStdout: "1.2.3-rc.1\n", wantChart: "1.2.3-rc.1"},
		{args: []string{"qualify", "a b"}, chart: "1.2.3", wantCode: 2, wantStderr: `"a b" is not a qualifier`, wantChart: "1.2.3"},
		{args: []string{"qualify", ""}, chart: "1.2.3-BETA", wantCode: 2, wantStderr: usage, wantChart: "1.2.3-BETA"},
		{args: []string{"qualify"}, chart: "1.2.3", wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{args: []string{"unqualify"}, chart: "1.2.3-SNAPSHOT", wantStdout: "1.2.3\n", wantChart: "1.2.3"},
		{args: []string{"unqualify", "SNAPSHOT"}, chart: "1.2.3-SNAPSHOT", wantCode: 2, wantStderr: usage, wantChart: "1.2.3-SNAPSHOT"},
		{args: []string{"qualify", "BETA"}, chart: "1.2", wantCode: 1, wantStderr: `"1.2" is not a version`, wantChart: "1.2"},
		{args: []string{"-version"}, chart: "1.2", wantStdout: "versync " + meta.Version + "\n", wantChart: "1.2"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " ")+" "+tt.chart, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFile(t, ".versync.yaml", config)
			writeFile(t, "Chart.yaml", chart(tt.chart))

			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("run(%q) = %d, want %d, stderr %q", tt.args, code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
			b, err := os.ReadFile("Chart.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if got := string(b); got != chart(tt.wantChart) {
				t.Errorf("Chart.yaml = %q, want %q", got, chart(tt.wantChart))
			}
		})
	}
}

func TestRunBumpFailsToWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, ".versync.yaml", config)
	writeFile(t, "real.yaml", chart("1.2.3"))
	if err := os.Symlink("real.yaml", "Chart.yaml"); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"bump", "patch"}, &stdout, &stderr); code != 1 {
		t.Errorf("run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Chart.yaml is not a regular file") {
		t.Errorf("stderr = %q, want the symlink refused", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

func TestRunWithoutConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := run([]string{"check"}, &stdout, &stderr); code != 1 {
		t.Errorf("run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), ".versync.yaml") {
		t.Errorf("stderr = %q, want it to name .versync.yaml", stderr.String())
	}
}

func TestRunWithoutChangeWritesNothing(t *testing.T) {
	tests := []struct {
		args  []string
		chart string
	}{
		{args: []string{"check"}, chart: "1.2.3"},
		{args: []string{"unqualify"}, chart: "1.2.3"},
		{args: []string{"qualify", "BETA"}, chart: "1.2.3-BETA"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFile(t, ".versync.yaml", config)
			writeFile(t, "Chart.yaml", chart(tt.chart))
			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes("Chart.yaml", old, old); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code != 0 {
				t.Fatalf("run(%q) = %d, stderr %q", tt.args, code, stderr.String())
			}
			if stdout.String() != tt.chart+"\n" {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.chart+"\n")
			}
			info, err := os.Stat("Chart.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if !info.ModTime().Equal(old) {
				t.Errorf("Chart.yaml was written, modified at %s", info.ModTime())
			}
		})
	}
}

func TestRunWithConfigFlag(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		config     string
		wantCode   int
		wantStdout string
		wantStderr string
		wantChart  string
	}{
		{name: "check", args: []string{"-config", "repo/.versync.yaml", "check"}, config: config, wantStdout: "1.2.3\n", wantChart: "1.2.3"},
		{name: "bump", args: []string{"--config=repo/.versync.yaml", "bump", "minor"}, config: config, wantStdout: "1.3.0\n", wantChart: "1.3.0"},
		{name: "missing file", args: []string{"-config", "repo/other.yaml", "check"}, config: config, wantCode: 1, wantStderr: "other.yaml", wantChart: "1.2.3"},
		{name: "unknown flag", args: []string{"-dir", "repo", "check"}, config: config, wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{name: "flag without value", args: []string{"-config"}, config: config, wantCode: 2, wantStderr: usage, wantChart: "1.2.3"},
		{
			name:       "file outside the config's directory",
			args:       []string{"-config", "repo/.versync.yaml", "check"},
			config:     "type: semver\nfiles:\n  - path: ../Chart.yaml\n    pattern: '^version: (\\S+)$'\n",
			wantCode:   1,
			wantStderr: "path escapes from parent",
			wantChart:  "1.2.3",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("repo", 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, "repo/.versync.yaml", tt.config)
			writeFile(t, "repo/Chart.yaml", chart("1.2.3"))
			writeFile(t, "Chart.yaml", chart("1.2.3"))

			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("run(%q) = %d, want %d, stderr %q", tt.args, code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
			for path, want := range map[string]string{"repo/Chart.yaml": tt.wantChart, "Chart.yaml": "1.2.3"} {
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if got := string(b); got != chart(want) {
					t.Errorf("%s = %q, want %q", path, got, chart(want))
				}
			}
		})
	}
}

func chart(version string) string {
	return "apiVersion: v2\nname: app\nversion: " + version + "\nappVersion: \"" + version + "\"\n"
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
