# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Scope

versync only reads and rewrites version strings in files. It has no git, no `git-cliff`, no forge and no network
access, and it should stay that way: tagging, comparing versions against commits and cutting releases belong to the
caller, such as a CI pipeline. Keep it as small as the job allows and the standard library plus the YAML library as its
only dependencies.

## Types

A version type is a `versioning.Scheme`: it validates versions, raises them by named steps and sets or removes their
qualifier. `internal/versioning` handles config and files and treats versions as plain strings; each type lives in its
own package, such as `internal/semver`, and is registered by name in `schemes` in `internal/versioning/scheme.go`. A
new type needs a package, a registry entry, tests and a row in the README's types table.

## Guarantees

Tests lock these down. Do not weaken them:

- Every pattern matches exactly one line, has exactly one capture group, and all locations hold the same version.
- `bump` rewrites only the captured text, so formatting and line endings stay as they are.
- `bump` verifies the new content in memory before writing, and writes nothing if it would not read back as the new
  version.
- Files are written to temporary files next to them and renamed over the originals only after all of them are
  written. Temporary files are removed on failure, and file modes are kept.
- All file access goes through `os.Root`, so paths leaving the configuration file's directory are refused. Symlinks
  are refused because a rename would replace them.

## Commands

Everything goes through the `Makefile` inside `nix develop`, as the pipelines in `.forgejo/workflows` do:

```shell
nix develop --command make clean dependencies checkstyle build-all scan security test-coverage
nix build -L
```

`nix build` fails first when `vendorHash` in `flake.nix` is stale after a dependency change. Renovate updates it
through `flakehash`; by hand, take the hash from the error.

## Conventions

- Conventional commits, also as branch prefixes (`feat/`, `fix/`, `chore/`, `ci/`).
- Tests are table driven and black box (`package versioning_test`, `package semver_test`). Every behaviour change gets
  a test.
- Releases are automatic, from the version in the files `.versync.yaml` lists (`flake.nix`, `internal/meta/pkg.go`).
  CI fails unless that version matches the commits since the last tag, so a `feat`, or a breaking change while the
  major version is 0, needs `go run . bump minor` in the same MR. See the README.
