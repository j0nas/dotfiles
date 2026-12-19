---
name: agent-browser
description: Drive a real browser from the shell with the agent-browser CLI. Use for anything that needs a live web page — opening sites, clicking, filling forms, logging in, screenshots, scraping rendered pages, testing or dogfooding a web app — and for automating Electron desktop apps such as Slack, VS Code or Discord. Also the fallback when a fetch is blocked, empty or JS-rendered. Prefer it over other browser tools.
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

## The agents' Brave: bot walls and logins

On a CAPTCHA or bot wall (eBay's "verify yourself", Cloudflare's "Just a moment…"), or a page behind a login, switch to the agents' Brave on the Mac: a separate profile on CDP port 9222 with its own cookies and the logins Jonas made for agents.

1. Check it: `curl -s -m 3 127.0.0.1:9222/json/version`.
   - No answer: start it with `brave-agent` (a shell function) and check again.
   - Empty answer: Jonas's own Brave holds the port. Ask him to untick remote debugging at brave://inspect/#remote-debugging.
2. Work in your own tab and close it after: `agent-browser --cdp 9222 tab new --label <name> <url>`, then `agent-browser tab close <name>`.
3. Still challenged, or the login is missing: ask Jonas to solve it or sign in in that window. Never solve a challenge yourself.

Never attach to Jonas's own Brave, or launch or restart it with a debugging port: that profile holds all his sessions.
