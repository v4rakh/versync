// Package semver implements semantic versions like 1.2.3, with an optional qualifier like 1.2.3-SNAPSHOT and without
// build metadata.
package semver

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
)

const qualifierChars = `[0-9A-Za-z][0-9A-Za-z.-]*`

var (
	versionPattern   = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:-(` + qualifierChars + `))?$`)
	qualifierPattern = regexp.MustCompile(`^` + qualifierChars + `$`)
)

// Scheme is the semantic versioning scheme. Its steps are patch, minor and major.
type Scheme struct{}

type version struct {
	major, minor, patch int
	qualifier           string
}

func (v version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if v.qualifier != "" {
		s += "-" + v.qualifier
	}
	return s
}

// Validate returns an error unless v is a version like 1.2.3 or 1.2.3-SNAPSHOT.
func (Scheme) Validate(v string) error {
	_, err := parse(v)
	return err
}

// Steps returns the steps Bump accepts.
func (Scheme) Steps() []string {
	return []string{"patch", "minor", "major"}
}

// Bump raises v by one step and keeps its qualifier. A minor step resets the patch number, a major step resets both
// others.
func (Scheme) Bump(v, step string) (string, error) {
	p, err := parse(v)
	if err != nil {
		return "", err
	}
	var raised *int
	switch step {
	case "patch":
		raised = &p.patch
	case "minor":
		p.patch = 0
		raised = &p.minor
	case "major":
		p.minor, p.patch = 0, 0
		raised = &p.major
	default:
		return "", fmt.Errorf("semver has no step %q", step)
	}
	if *raised == math.MaxInt {
		return "", fmt.Errorf("%s: %s number cannot be raised further", v, step)
	}
	*raised++
	return p.String(), nil
}

// Qualify sets the qualifier of v, the part after the first dash, or removes it if qualifier is empty. A qualifier
// starts with a letter or digit and holds only letters, digits, dots and dashes.
func (Scheme) Qualify(v, qualifier string) (string, error) {
	p, err := parse(v)
	if err != nil {
		return "", err
	}
	if qualifier != "" && !qualifierPattern.MatchString(qualifier) {
		return "", fmt.Errorf("%q is not a qualifier: it starts with a letter or digit and holds only letters, digits, dots and dashes", qualifier)
	}
	p.qualifier = qualifier
	return p.String(), nil
}

func parse(s string) (version, error) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return version{}, fmt.Errorf("%q is not a version like 1.2.3 or 1.2.3-SNAPSHOT", s)
	}
	var parts [3]int
	for i, p := range m[1:4] {
		n, err := strconv.Atoi(p)
		if err != nil {
			return version{}, fmt.Errorf("parse version %q: %w", s, err)
		}
		parts[i] = n
	}
	return version{major: parts[0], minor: parts[1], patch: parts[2], qualifier: m[4]}, nil
}
