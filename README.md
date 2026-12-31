# Tacktic

Tacktic steers coding agents through budget and risk management. It gives the
agent targets for how big a change should be and which risky files it touches,
then reports the change against them. The size targets are at most 10 changed
files and about 500 changed lines. Above 15 files or 1000 lines, the agent
stops, says what the change contains and asks you.

It works with Claude Code, and also with Mistral Vibe, Mistral AI's terminal
coding agent (started with the `vibe` command), and with Antigravity, Google's
coding agent (started in the terminal with the `agy` command), for people who
use them next to Claude Code.

## Quickstart

Download the tarball for your platform (`darwin_arm64` or `linux_amd64`) and
`SHA256SUMS` from the [latest release](https://github.com/advt3/tacktic/releases/latest), then:

```sh
sha256sum --ignore-missing -c SHA256SUMS   # on macOS: shasum -a 256 -c SHA256SUMS --ignore-missing
tar -xzf tacktic_<version>_<os>_<arch>.tar.gz
mv tacktic ~/.local/bin/                   # any directory on your PATH
tacktic install                            # register the plugin with Claude Code
cd my-repo
tacktic update                             # pack your own skills (skills_source in ~/.tacktic/settings.yaml)
tacktic enroll                             # turn Tacktic on for this repository
tacktic check                              # compare the current change with the targets
```

`tacktic update` reads `~/.tacktic/settings.yaml`, a file per machine that lives
outside any repository:

```yaml
schema: 1
skills_source: ~/path/to/your/skills
```

`skills_source` must be an absolute path or start with `~/`. Unknown keys are an error.

With `vibe` on the PATH, `tacktic update` also packs the skills in a plain form
into `~/.tacktic/vibe-skills` and writes `~/.vibe/config.d/tacktic.toml` (under
`VIBE_HOME` if set), which adds that folder to Vibe's `skill_paths`. Vibe
re-reads skills when they change, so later updates need no restart.
`tacktic uninstall` removes only what it wrote. Vibe asks once before running
`tacktic status`.

Antigravity is Google's coding agent; you start it in the terminal with `agy`.
With `agy` on the PATH, `tacktic update` also packs the skills in a plain form
as a plugin in `~/.tacktic/agy-plugin`, checks it with `agy plugin validate`
and installs it with `agy plugin install`. Antigravity installs a copy, so
every `tacktic update` installs it again, and new Antigravity sessions see the
edited skills. `tacktic uninstall` removes only the `tacktic` plugin. Antigravity's
own settings and permissions are never edited, and nothing is written into a
repository. Antigravity asks once before running `tacktic status`.

## The size check runs by itself

In an enrolled repository a hook shows the `tacktic check` report when the agent
finishes a change or runs `gh pr create`. If the check breaks, the hook stops the
agent and shows the error. `tacktic install` adds the hooks to Claude Code;
`tacktic update` adds them to Antigravity and Vibe (in `~/.vibe/plugins/tacktic`).

Shell completion for bash, zsh and fish: add `source <(tacktic completion bash)`
(or `zsh`) to your shell rc file, or for fish run
`tacktic completion fish > ~/.config/fish/completions/tacktic.fish`.

See [docs/usage.md](docs/usage.md) for all commands and defaults, and
[docs/dev.md](docs/dev.md) to build from source or contribute.

## License

[MIT](LICENSE)
