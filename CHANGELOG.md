# Changelog

## 0.1.0

- `tacktic install` registers a Tacktic plugin with one sample skill in Claude Code for your user; `tacktic uninstall` removes it.
- `tacktic enroll` / `tacktic unenroll` turn Tacktic on or off for a git repository. Enrollment lives in `~/.tacktic/projects.yaml`; nothing is written to the repository.
- `tacktic version` prints semver plus a UTC build timestamp, for example `0.1.0+20261222T0704Z`.
