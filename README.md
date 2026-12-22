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

Releases are tagged `vX.Y.Z`; `task build` adds a UTC build timestamp.
