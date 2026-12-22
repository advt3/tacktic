# Usage

## Commands

```sh
tacktic install     # register the plugin with Claude Code (user scope)
tacktic enroll      # turn Tacktic on for this repository
tacktic status      # say whether Tacktic is on here (the sample skill runs this)
tacktic check       # compare the current change with the targets (--base <ref>)
tacktic settings    # print the built-in defaults
tacktic unenroll    # turn it off for this repository
tacktic uninstall   # remove the plugin
tacktic version     # print the version
```

## Defaults

`tacktic settings` prints them, sprawl first: `target_files` and `target_dirs`,
then `target_diff_lines`, then the risk surfaces (glob patterns for auth, secrets,
migrations, CI and dependency files). All are targets the agent aims for, never a
hard stop. In an enrolled repository the `tacktic:sample` skill passes them to the
agent and asks it to run `tacktic check` when it finishes; elsewhere it says
Tacktic is off.

## Check

`tacktic check` reports the change (staged, unstaged and untracked) against the
targets: files, then directories, then lines, then the risk surfaces it touches.
It exits 0 even when over target, and 1 only on errors such as not a git
repository or an unknown base.

## State

Tacktic keeps `~/.tacktic/projects.yaml` and `~/.tacktic/install.yaml`, both
schema-versioned. It never writes anything into a repository.
