# Usage

<!-- Built by `task docs` from the command help in internal/cli/cli.go. Edit that file, not this one. -->

Steers coding agents through budget and risk management.

## tacktic install

Register the Tacktic plugin with Claude Code for your user.

Records the install in ~/.tacktic/install.yaml. The plugin carries the hooks that run the size check.

## tacktic update

Pack your own skills into the Tacktic plugin.

Packs the skills in the folder named by skills_source (in ~/.tacktic/settings.yaml) into the installed plugin and gives each the tacktic status line, so it says Tacktic is off in repositories that are not enrolled. skills_source must be an absolute path or start with ~/, for example `schema: 1` then `skills_source: ~/path/to/your/skills`. Stops at the first problem and changes nothing. Run tacktic install first; run update again after every install. New Claude Code sessions use the result. Mistral Vibe is Mistral AI's terminal coding agent, started with the vibe command; this is for people who use it next to Claude Code. When vibe is on the PATH, the skills are also packed in a plain form into ~/.tacktic/vibe-skills and a small file ~/.vibe/config.d/tacktic.toml (or under VIBE_HOME) points Mistral Vibe at that folder; Vibe re-reads skills when they change. The size check hooks are a Vibe plugin in ~/.vibe/plugins/tacktic, which new sessions load. Uninstall removes only those three. Antigravity is Google's coding agent, started in the terminal with the agy command; this too is for people who use it next to Claude Code. When agy is on the PATH, the skills are also packed in a plain form as a plugin with the size check hooks in ~/.tacktic/agy-plugin, checked with agy plugin validate and installed with agy plugin install. Antigravity installs a copy, so every update installs it again. Uninstall removes only the tacktic plugin from Antigravity. Antigravity's settings and permissions are never edited.

## tacktic uninstall

Remove Tacktic's plugin files and registration.

## tacktic enroll

Turn Tacktic on for the current git repository.

Records the repository in ~/.tacktic/projects.yaml. Tacktic never writes anything into a repository.

## tacktic unenroll

Turn Tacktic off for the current git repository.

## tacktic settings

Print the built-in defaults, sprawl first.

Prints target_files, stop_files and target_dirs, then target_diff_lines and stop_diff_lines, then the risk surfaces (glob patterns for auth, secrets, migrations, CI and dependency files). The target_ values are what the agent aims for. Above 15 changed files (stop_files) or 1000 changed lines (stop_diff_lines) the agent stops, says what the change contains and asks the person.

## tacktic status

Say whether Tacktic is on here. Used by the sample skill.

In an enrolled repository the tacktic:sample skill passes the defaults to the agent and says a hook runs the size check. The target is at most 10 changed files. Above 15 changed files or 1000 changed lines the agent stops, says what the change contains and asks the person. Elsewhere it says Tacktic is off.

## tacktic check

Compare the current change with the targets and say when to stop and ask.

Reports the change (staged, unstaged and untracked) against the targets: files, then directories, then lines, then the risk surfaces it touches. The lines row shows the total, how many are production and how many are tests and config; the targets and the stop use the total. Tests are test files by name and anything under test, tests or testdata; config is yaml, json, toml, xml, ini, cfg, conf, properties, lock, go.mod, go.sum and .gitignore files; everything else, docs included, is production. Over target means carry on; the file target is at most 10 changed files. Above 15 changed files or 1000 changed lines it says to stop, say what the change contains and ask the person, not to trim it. Exits 0 in both cases, and 1 only on errors such as not a git repository or an unknown base.

- `--base`: Compare with the merge-base of HEAD and this ref instead of the default branch.

## tacktic hook

Run the size check for an agent's hook.

The agents' hooks call this; you do not need to. It reads the hook's JSON on stdin and, in an enrolled repository, shows the tacktic check report when the agent finishes a change or runs gh pr create. If the check breaks, its answer stops the agent and shows the error. Elsewhere it says nothing. The guard event runs before a model call in Antigravity and Vibe, where it stops the agent on a broken check.

## tacktic completion

Print the shell completion script for bash, zsh or fish.

Prints a script that completes tacktic commands and flags. The script calls tacktic itself, so completions always match the installed version. Enable it for new shells: bash, add `source <(tacktic completion bash)` to ~/.bashrc; zsh, add `source <(tacktic completion zsh)` to ~/.zshrc; fish, run `tacktic completion fish > ~/.config/fish/completions/tacktic.fish`.

## tacktic version

Print the version.
