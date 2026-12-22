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
tacktic settings    # print the built-in defaults
tacktic unenroll    # turn it off
tacktic uninstall   # remove the plugin
tacktic version     # print the version
```

## Defaults

`tacktic settings` prints them, sprawl first: `target_files` and `target_dirs`,
then `target_diff_lines`, then the risk surfaces (glob patterns for auth, secrets,
migrations, CI and dependency files). All are targets the agent aims for, never a
hard stop. In an enrolled repository the `tacktic:sample` skill passes them to the
agent; elsewhere it says Tacktic is off.

## State

Tacktic keeps `~/.tacktic/projects.yaml` and `~/.tacktic/install.yaml`, both
schema-versioned. It never writes anything into a repository.

## Versions

The number comes from the git tag, and `task build` adds a UTC build timestamp.
There are no tags yet, so a build shows `0.0.0-dev+<timestamp>`.

## Not built yet

- User and project overrides
- A diff check against the targets
- A test of the skill in a real Claude Code session
- Plan approval for mid and high risk work
- Hooks
- Other agents

## Contributing

Keep each increment to about 500 changed lines, in few files and few directories.
That is a target, not a limit.
