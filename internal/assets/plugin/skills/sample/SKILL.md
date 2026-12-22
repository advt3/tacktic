---
name: sample
description: Tacktic sample skill. Use when the user asks for the Tacktic check phrase or whether Tacktic is turned on in this repository.
version: {{VERSION}}
allowed-tools: Bash({{BIN_RAW}} status)
---

# Tacktic sample skill ({{VERSION}})

The line below is produced by the Tacktic binary for the current directory, so
it differs between enrolled and unenrolled repositories. Follow what it says.

!`{{BIN}} status`
