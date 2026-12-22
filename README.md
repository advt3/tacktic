# Tacktic

Tacktic steers coding agents through budget and risk management. It is guidance,
not a gate: at this stage it has no plan or approval step.

## Build and use

```sh
task build          # build into build/
task test           # vet and test
task test:coverage  # test with a coverage gate (total must stay at or above COVERAGE_MIN in Taskfile.yml)
task install        # build and install the binary
tacktic install     # register the plugin with Claude Code (user scope)
cd my-repo
tacktic enroll      # turn Tacktic on for this repository
tacktic status      # say whether Tacktic is on here (the sample skill runs this)
tacktic check       # compare the current change with the targets (--base <ref>)
tacktic settings    # print the built-in defaults
tacktic unenroll    # turn it off
tacktic uninstall   # remove the plugin
tacktic version     # print the version
```

## Install

Download the tarball for your platform (`darwin_arm64` or `linux_amd64`) and
`SHA256SUMS` from the latest GitHub release, then:

```sh
sha256sum --ignore-missing -c SHA256SUMS   # on macOS: shasum -a 256 -c SHA256SUMS --ignore-missing
tar -xzf tacktic_<version>_<os>_<arch>.tar.gz
mv tacktic ~/.local/bin/                   # any directory on your PATH
tacktic install                            # register the plugin with Claude Code
cd my-repo && tacktic enroll               # turn Tacktic on for a repository
```

Releases are cut by pushing a `v*` tag, for example `v0.1.0`.

## Defaults

`tacktic settings` prints them, sprawl first: `target_files` and `target_dirs`,
then `target_diff_lines`, then the risk surfaces (glob patterns for auth, secrets,
migrations, CI and dependency files). All are targets the agent aims for, never a
hard stop. In an enrolled repository the `tacktic:sample` skill passes them to the
agent and asks it to run `tacktic check` when it finishes; elsewhere it says
Tacktic is off.

`tacktic check` reports the change (staged, unstaged and untracked) against the
targets: files, then directories, then lines, then the risk surfaces it touches.
It is guidance: it exits 0 even when over target, and 1 only on errors such as
not a git repository or an unknown base.

## State

Tacktic keeps `~/.tacktic/projects.yaml` and `~/.tacktic/install.yaml`, both
schema-versioned. It never writes anything into a repository.

## Versions

The number comes from the git tag, and `task build` adds a UTC build timestamp.
There are no tags yet, so a build shows `0.0.0-dev+<timestamp>`.

## Not built yet

- User and project overrides
- A test of the skill in a real Claude Code session
- Plan approval for mid and high risk work
- Hooks
- Other agents

## Contributing

Keep each increment to about 500 changed lines, in few files and few directories.
That is a target, not a limit.
