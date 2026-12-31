# Contributing

## Setup

You need Go (the version in `go.mod`) and [Task](https://taskfile.dev).

```sh
task build          # build into build/
task test           # vet and test
task test:coverage  # test with a coverage gate (COVERAGE_MIN in Taskfile.yml)
task install        # build and install the binary with go install
task docs           # rebuild docs/usage.md from the command help
```

`docs/usage.md` is built from the `help` tags and `Help()` methods in
`internal/cli/cli.go`. Change those, then run `task docs`. A test fails when the
file is stale.

CI runs `gofmt -l .` and `task test:coverage` on every push to `main` and every
pull request. Run both before you open one.

## Changes

- Open an issue first for anything larger than a fix, so we agree on the shape.
- Keep each increment to at most 10 changed files and about 500 changed lines,
  in few directories. Those are targets. Above 15 changed files or 1000 changed
  lines, stop, say what the change contains and ask.
- Fail fast: stop at the first error. No silent fallbacks or retries.
- Defaults live in the binary. User configuration holds only overrides.
- Add or update tests with the code. Coverage must stay at or above the gate.

By contributing you agree your work is released under the [MIT license](../LICENSE).

## Layout

- `cmd/tacktic` — the entry point
- `internal/` — one package per command or concern (`check`, `enroll`,
  `hook`, `install`, `settings`, ...); `internal/assets` holds the Claude Code plugin.
  `internal/skills` packs skills in a Claude form (`!`cmd`` status line,
  `allowed-tools`) or a plain form for agents without those (status as an
  instruction, no `allowed-tools`). `install.Runner` runs any agent's own CLI
  command by name.

## Versions and releases

The version comes from the git tag, and `task build` adds a UTC build
timestamp. Without a tag a build shows `0.0.0-dev+<timestamp>`.

Push a `v*.*.*` tag, for example `v0.1.0`, to cut a release. The release
workflow tests, cross-compiles the targets in `RELEASE_TARGETS`, and publishes
the tarballs and `SHA256SUMS` to GitHub.

## Not built yet

- User and project overrides
- A test of the skill in a real Claude Code session
- Plan approval for mid and high risk work
- Other agents
