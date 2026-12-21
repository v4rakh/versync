package versioning

import (
	"maps"
	"slices"
	"strings"

	"git.myservermanager.com/varakh/versync/internal/semver"
)

// Scheme decides which strings are versions and how a version is raised.
type Scheme interface {
	// Validate returns an error unless v is a version of the scheme.
	Validate(v string) error
	// Steps returns the steps Bump accepts.
	Steps() []string
	// Bump raises v by step, which is one of Steps, and keeps its qualifier.
	Bump(v, step string) (string, error)
	// Qualify sets the qualifier of v, or removes it if qualifier is empty.
	Qualify(v, qualifier string) (string, error)
}

var schemes = map[string]Scheme{
	"semver": semver.Scheme{},
}

func schemeNames() string {
	return strings.Join(slices.Sorted(maps.Keys(schemes)), ", ")
}
