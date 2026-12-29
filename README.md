# versync

Checks and raises the version that several files of a repository hold, such as a `flake.nix`, a Go constant, a
`package.json` and a Helm chart.

## Usage

```shell
versync [-config path] check
versync [-config path] bump <step>
versync [-config path] qualify <qualifier>
versync [-config path] unqualify
versync -version
```

`-config` names the configuration file, `.versync.yaml` by default. The files it lists are relative to its directory.

`check` prints the version and fails if a file is missing it, the files disagree or the version does not fit the
configured type.

`bump` raises the version in every file by one step of the configured type and prints the new version. It leaves the
qualifier as it is.

`qualify` sets or replaces the qualifier, such as `SNAPSHOT` in `1.2.3-SNAPSHOT`, and `unqualify` removes it. Both
print the new version. If the version would not change, they write nothing.

Exit codes: 0 on success, 1 on any error, 2 on wrong usage, an unknown step or an invalid qualifier.

## Types

The `type` in the configuration decides which strings are versions, which steps `bump` takes and what a qualifier is.

| Type     | Versions                                          | Steps                     |
|----------|---------------------------------------------------|---------------------------|
| `semver` | `MAJOR.MINOR.PATCH` with an optional `-QUALIFIER` | `patch`, `minor`, `major` |

For `semver`, a minor step resets the patch number and a major step resets both others: `1.9.9-SNAPSHOT` becomes
`1.9.10-SNAPSHOT`, `1.10.0-SNAPSHOT` or `2.0.0-SNAPSHOT`. The qualifier is everything after the first dash, such as
`SNAPSHOT`, `BETA`, `rc.1` or `beta-2`. It starts with a letter or digit and holds only letters, digits, dots and
dashes. A `v` prefix and build metadata like `+build` are not versions.

## Configuration

The configuration file names the type and lists every place that holds the version, relative to the file's directory.
Each `pattern` is a [Go regular expression](https://pkg.go.dev/regexp/syntax) with exactly one capture group, the
version, and must match exactly one line of its file. A file with two versions is listed twice. `bump` rewrites only
the captured text, so indentation and formatting stay as they are. Each file is replaced atomically through a temporary
file next to it, and only once all of them are written. Paths outside the configuration file's directory and symlinks
are refused.

```yaml
type: semver
files:
  - path: flake.nix
    pattern: '^\s*version = "([^"]+)";$'
  - path: internal/meta/pkg.go
    pattern: '^\s*Version\s*=\s*"([^"]+)"$'
  - path: web/package.json
    pattern: '^\s*"version": "([^"]+)",$'
  - path: chart/app/Chart.yaml
    pattern: '^version: (\S+)$'
  - path: chart/app/Chart.yaml
    pattern: '^appVersion: "([^"]+)"$'
```

## Installation

```shell
nix run git+https://git.myservermanager.com/varakh/versync -- check
```

Or add the flake as an input and put `inputs.versync.packages.${system}.default` into the development shell.

## Development

Everything goes through the `Makefile` inside the development shell, as the pipelines in `.forgejo/workflows` do:

```shell
nix develop --command make clean dependencies checkstyle build-all scan security test-coverage
nix build -L
```

`make test` runs only the tests and `make build` builds `bin/versync` for this platform. Renovate keeps the
dependencies current and updates the `vendorHash` in `flake.nix` along with them.

## Releases

The version in `flake.nix` and `internal/meta/pkg.go`, as `.versync.yaml` lists them, is always the version of the next
release. On every push, the [version guard](https://git.myservermanager.com/msm/forgejo-actions-version-guard), run
with versync built from the pushed commit, requires it to be the next patch after the last tag, unless the commits
since then call for more: a `feat` or, while the major version is 0, a breaking change needs the next minor version.
From 1.0.0 on, a breaking change needs the next major version. An MR that adds the first such commit since the last
release raises the version itself with `go run . bump minor` or `go run . bump major`.

The `release.yaml` workflow releases `main` through
[auto-release](https://git.myservermanager.com/msm/forgejo-actions-auto-release):

* on the 1st of every month at 04:00 UTC, if the pipeline passed on the latest commit of `main`, never a major version
* when run by hand on `main`, majors included. It does not check the pipeline, so start it only on a green `main`

It releases only if there are commits since the last tag that would appear in the changelog. It tags the current commit
with the version from the files, keeping the `v` prefix of the last tag, raises them to the next patch in a
`release: prepare next cycle` commit and pushes both. The same run then publishes the tag: the binaries and a Forgejo
release with the changelog from `git-cliff`. Pushing a tag publishes nothing.
