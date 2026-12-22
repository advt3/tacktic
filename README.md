# Tacktic

Steers coding agents through budget and risk management. Work in progress.

```sh
task install        # build and install the binary
tacktic install     # register the plugin with Claude Code (user scope)
cd my-repo
tacktic enroll      # turn Tacktic on for this repository; adds no files to it
tacktic unenroll    # turn it off
tacktic uninstall   # remove the plugin
```

Enrollment is kept in `~/.tacktic/projects.yaml`. In an enrolled repository the
`tacktic:sample` skill answers the check phrase; elsewhere it says Tacktic is off.

`tacktic settings` prints the built-in defaults, sprawl first: `target_files: 8`,
`target_dirs: 3`, `target_diff_lines: 500` and a short list of risk surfaces. They are
targets the agent aims for, never a hard stop. In an enrolled repository the sample
skill passes them to the agent; elsewhere it stays inert. There are no overrides yet.

Releases are tagged `vX.Y.Z`; `task build` adds a UTC build timestamp.
