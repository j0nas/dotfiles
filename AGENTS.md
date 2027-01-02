# Dotfiles repo managed by chezmoi (macOS only)

Each script and config explains itself in its header: read it before changing one. This file holds what spans files.

## Rules

- **Idempotent**: `chezmoi apply`, `setup.sh` and every `run_*` script can be re-run on an existing install.
- **A first apply on a new Mac works**, with no SSH key, no login shell and only what `setup.sh` installed. It puts Homebrew on PATH, so scripts call `brew` and cask CLIs by name. CI runs it all (`.github/workflows/new-mac.yml`).
- **This repo is public**, commit messages included.
- **No usernames**: `{{ .chezmoi.username }}` / `{{ .chezmoi.homeDir }}` in templates, `$USER` / `$HOME` in scripts.
- **No model IDs**: use the aliases (`opus`, `sonnet`, `haiku`, `fable`), in `modelSettings` too. One exception: `env` in `Claude-settings.personal.json` pins `opus` and `sonnet` to 5.6, because Claude Code 2.1.352 resolves them to 5.5. Raise or drop the pins when a newer model ships.
- `.tmpl` only where something is templated. Repo-only files go in `.chezmoiignore`, whose patterns match **target** paths.
- Shared data: `.chezmoi.toml.tmpl` (facts about the Mac; run `chezmoi init` after editing) and `.chezmoidata.yaml` (package lists). Read an asked fact with `get . "<key>"` or `hasKey`, since a Mac initialised before it was added lacks the key.
- Aliases go in `dot_config/zsh/aliases.zsh`.

## Scripts

- `.chezmoiscripts/run_*` run alphabetically by name without the prefix, interleaved with files by target path, so before `.claude` and `.config` are written. **One that reads a target file needs `after_`.**
- State that can change (lists, versions, defaults) goes in a `run_onchange_` keyed on it (`{{ include "file" | sha256sum }}` or the data var), with a week key, `{{ div (now | unixEpoch) 604800 }}`, if it should also self-heal. `run_once_` is for a one-time step with no state. A bare `run_` slows every apply.
- A run that skips ("not installed yet") counts as done. Fail instead, or put the condition in the rendered script (`install-hueforge`).
- A cask upgrade can stop an apply at a sudo prompt, where an agent's apply hangs, in the background too. Agents use `chezmoi apply --exclude=scripts` and run a changed script by itself (`/dotfiles`, step 4).

## Where things go

- **CLI tools**: mise (`dot_config/mise/config.toml`) before any other route, with a `postinstall` hook for setup after each upgrade. `minimum_release_age` is a supply-chain cooldown that an exact pin bypasses.
- **Apps and VS Code extensions**: `.chezmoidata.yaml`. A personal Mac uninstalls what isn't declared. No existence guards around installs.
- **Other downloads**: a pinned version and a sha256, in `.chezmoiexternal.toml` if it's a plain file under `$HOME`.
- **Our own CLI tools**: Go, in `tools/cmd/<name>/`, standard library where possible. The apply builds them into `~/.local/bin`. Keep `go.mod`'s `go` line a minor version, so it can't fetch a toolchain past mise's.
- **Files an app rewrites itself**: a `modify_` template that sets only the managed keys, or a symlink to a repo-only file the app writes into (`Code-settings.json`, `Tinycast-settings.json`; a work Mac has its own files, into which the keys that changed in the repo are merged), whose changes `/dotfiles` commits.
- **Profiles**: `personal` or `work` (the default). What you add is shared unless listed as personal: packages under `personal:` in `.chezmoidata.yaml`, files, scripts, skills and rules in the profile block of `.chezmoiignore`, Claude settings in `Claude-settings.personal.json`. Behaviour that differs is an `eq (get . "profile") "personal"` in the template. What a work Mac's apps write stays out of the clone.
- **One desk's hardware**: a self-contained dir gated on a flag in `.chezmoi.toml.tmpl`, like `g9_desk` → `dot_config/g9-desk/` (see its README).
- **The Windows desktop** isn't a chezmoi target: `stationary/setup.sh` sets it up over SSH. Its private details stay in `~/.claude/secrets`.
- **Retiring a managed file**: `git rm` the source and add an empty `remove_<target name>` beside it, or the target stays on every Mac. Drop the tombstone once all have applied.

## Claude Code

- **Skills** `skills/<name>/` and **rules** `rules/<name>.md` reach `~/.claude` through a stub, `dot_claude/<kind>/symlink_<name>[.md].tmpl`. Editing one there edits the source; commit with `/dotfiles`.
- Every rule loads into every session, so a rule is a short trigger and the procedure goes in a skill. A slash command is a skill too: T3 Code offers files in `~/.claude/commands` only at the start of a message.
- **Settings**: `dot_claude/modify_settings.json` merges `Claude-settings.json` over the live file, and its header says which keys it resets. To retire a key, add it to the `unset` list there. `MM .claude/settings.json` in `chezmoi status` is normal.
- **Kept out of sessions**, since each costs thousands of tokens at every start: MCP servers registered for all projects, the claude.ai connectors, artifacts, and the Workflow and ReportFindings tools (`/codebase-baseline` and `/code-review` manage without them). A project that needs a server runs `claude mcp add` in its folder. It can't turn artifacts back on for itself (tested on 2.1.352): they return for every project when `CLAUDE_CODE_DISABLE_ARTIFACT` goes from `Claude-settings.json`.
- **Updates**: `autoUpdatesChannel` is `stable`. Before moving a Mac off `latest`, set a local `minimumVersion` to the running version, or it rolls back; never commit that floor. For a model that needs a newer build, raise the floor and run `claude install <version>`.
- **Secrets and private notes**: `dot_claude/private_secrets/*.age` → `~/.claude/secrets/`, for Macs whose key is in `.age-recipients` (its header has the steps). A skill about something private is a public stub that reads its `*-notes.md`.
- **Tasks**: `rules/backlog.md` (every project tracks its work in its own `backlog/`, with the `backlog` CLI from mise), `skills/project-board/` and `tools/cmd/project-board`, which reads those folders and keeps no state of its own. This repo's own tasks are in `~/Desktop/projects/code/dotfiles/backlog/`, outside the repo since it is public.
- **Session log**: `rules/llm-sessions.md`, `skills/session-end/` and `tools/cmd/llm-log`. `llm-sessions/` is globally gitignored.

## Validation

- `.githooks/validate` holds every check, for the hooks and CI; its header lists them. Test a new check against a deliberately broken copy.
- The hooks validate what's staged and push after each commit. `--no-verify` bypasses them, CI doesn't.
- Never hand-edit `SHORTCUTS.md` or `.githooks/tool-versions`: pre-commit writes them, the first from `# sc: <trigger> | <description> | <section>` tags beside the bindings. A tool's defaults get a hand-written tag near where the tool is enabled.
