---
name: sample
description: Tacktic sample skill. Use when starting work that changes code in a repository. Gives budget and risk guidance (sprawl, size, risk surfaces) in enrolled repositories, and answers the Tacktic check phrase.
version: {{VERSION}}
allowed-tools: Bash({{BIN_RAW}} status), Bash({{BIN_RAW}} check)
---

# Tacktic sample skill ({{VERSION}})

The line below is produced by the Tacktic binary for the current directory, so
it differs between enrolled and unenrolled repositories. Follow what it says.

!`{{BIN}} status`

When you finish a change, run `{{BIN}} check`: it compares the change with the
targets. Aim for at most 10 changed files. Over a target, carry on. Above 15
changed files or 1000 changed lines, stop, say what the change contains and ask
the person; do not trim it to fit.
