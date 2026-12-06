---
name: agent-browser
description: Drive a real browser from the shell with the agent-browser CLI. Use for anything that needs a live web page — opening sites, clicking, filling forms, logging in, screenshots, scraping rendered pages, testing or dogfooding a web app — and for automating Electron desktop apps such as Slack, VS Code or Discord. Also the fallback when WebFetch is blocked, empty or JS-rendered. Prefer it over other browser tools.
allowed-tools: Bash(agent-browser:*)
---

# agent-browser

`agent-browser` is a browser-automation CLI (Chrome over CDP, accessibility-tree snapshots with `@eN` element refs). mise installs it, and its postinstall hook fetches the browser build.

This file only points at the real guide, which the CLI serves to match its installed version. Load it before the first command:

```bash
agent-browser skills get core          # the loop, waits, common tasks, troubleshooting
agent-browser skills list              # every guide this version has
```

The core guide ends with a table of reference guides to load for detailed flags. `skills get core --full` loads all of them at once; it is several times larger, so use it only when needed.

Guides for work outside ordinary web pages include `electron` (desktop apps), `slack` and `dogfood` (exploratory testing and bug hunts). Load one with `agent-browser skills get <name>`.

When to switch to the agents' Brave over CDP (bot walls, logins) is in the agent-browser rule.
