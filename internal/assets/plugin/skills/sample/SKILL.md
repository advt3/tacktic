---
name: sample
description: Tacktic sample skill. Use when starting work that changes code in a repository. Gives budget and risk guidance (sprawl, size, risk surfaces) in enrolled repositories, and answers the Tacktic check phrase.
version: {{VERSION}}
allowed-tools: Bash({{BIN_RAW}} status)
---

# Tacktic sample skill ({{VERSION}})

The line below is produced by the Tacktic binary for the current directory, so
it differs between enrolled and unenrolled repositories. Follow what it says.

!`{{BIN}} status`
