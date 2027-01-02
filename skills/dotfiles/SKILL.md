---
name: dotfiles
description: Make an environment change reproducible — route the change to the right file in the chezmoi dotfiles repo, apply the repo's conventions, and commit + push.
argument-hint: "[change you want to make, or empty to catch up on dirty state]"
---

You are working in the user's chezmoi dotfiles repo at `~/.local/share/chezmoi`. Read `~/.local/share/chezmoi/AGENTS.md` first if you haven't already this session — it documents the conventions you must follow.

## Step 0 — Sync first (always)

Before reading or editing anything, sync the source dir with its remote so your commit doesn't diverge: `git -C ~/.local/share/chezmoi pull --rebase --autostash`. chezmoi's autoPush (personal Macs) means a `chezmoi edit` on another machine can leave the remote ahead; pulling first avoids the rebase-conflict dance at push time. `--autostash` keeps any in-progress working-tree edits (catch-up mode) safe. If the rebase surfaces a conflict, resolve it before starting the requested change. Notes about this change go in the dotfiles repo's own log, so run `llm-log note` from the source dir.

## Two modes

### Forward mode (argument provided)
The argument describes a change the user wants persisted across machines.

1. **Route** the change to the right file/directory. Common patterns:
   - shell alias → `dot_config/zsh/aliases.zsh`
   - shell or git line for this Mac only, such as an employer's → `~/.config/zsh/local.zsh` or `~/.config/git/config`, both unmanaged and never committed
   - shared VS Code or Tinycast setting → `Code-settings.json` or `Tinycast-settings.json`
   - Homebrew brew or cask, or VS Code extension to keep → `.chezmoidata.yaml` (a one-off is just `brew install`, not a dotfiles change)
   - new personal skill or slash command → `skills/<name>/SKILL.md` + `dot_claude/skills/symlink_<name>.tmpl` (contents `{{ .chezmoi.sourceDir }}/skills/<name>`)
   - new rule (loaded into every Claude session) → `rules/<name>.md` + `dot_claude/rules/symlink_<name>.md.tmpl` (contents `{{ .chezmoi.sourceDir }}/rules/<name>.md`)
   - retire a managed file, symlink, skill or rule → `git rm` its source and add an empty `remove_<target name>` in the same source dir (e.g. `dot_claude/skills/remove_<name>`). Deleting the source alone leaves the old target on every machine.
   - setting in a file the app rewrites itself → `modify_<file>` template that reads `.chezmoi.stdin` and sets only the managed keys (examples: `dot_claude/modify_settings.json`, `private_Library/private_Application Support/private_obsidian/modify_obsidian.json`)
   - secret → `chezmoi edit ~/.claude/secrets/<file>.json` (existing) or `chezmoi add --encrypt ~/.claude/secrets/<file>.json` (new); the source lands at `dot_claude/private_secrets/encrypted_private_<file>.json.age`
   - notes that shouldn't be public (hosts, accounts, other people) → `~/.claude/secrets/<name>-notes.md`, encrypted beside the secrets, with a short public skill or command that reads them. Save an edit with `chezmoi encrypt --output "$(chezmoi source-path <file>)" <file>` (no autoCommit, unlike `chezmoi re-add`), and keep its commit message generic
   - macOS default → `.chezmoiscripts/run_onchange_macos-defaults.sh`
   - one-time setup task → `.chezmoiscripts/run_once_<name>.sh.tmpl` (alphabetical sort matters)
   - re-runs on content change → `.chezmoiscripts/run_onchange_<name>.sh.tmpl`
2. **Apply repo rules** from AGENTS.md: idempotency, no hardcoded usernames, a first apply on a new Mac still works, shared data via `.chezmoi.toml.tmpl` / `.chezmoidata.yaml`.
3. **Make the edit** in the chezmoi source dir.
4. **Apply** with `chezmoi apply --exclude=scripts` and read all the output. This both validates the template and lands the change locally. A full apply hangs when an agent runs it, in the background too: its weekly `brew bundle` can stop at a sudo prompt or upgrade the app this session runs in. Run each script the change touched by itself, `chezmoi apply ~/.chezmoiscripts/<name>.sh` (the name as `chezmoi managed --include=scripts` prints it), and report what it did; the mise-tools one also upgrades tools. Leave `install-packages.sh` to the user's next `chezmoi apply` in a terminal and say so. A new cask can go in now with `brew install --cask <name>`.
5. Proceed to **Commit**.

### Catch-up mode (no argument)
Find and persist any uncommitted edits in the source dir.

1. `git -C ~/.local/share/chezmoi status` and `git diff` to see what's there. On a work Mac, changes made inside VS Code or Tinycast are that Mac's own and don't show here.
2. If the working tree is clean, say so and exit.
3. Skim the diff. If anything looks accidental — a non-managed file appearing, an obviously half-finished edit, a hardcoded secret in plaintext — pause and ask before continuing.
4. Apply as in step 4 above, to land any pending source-dir changes locally before committing.
5. Otherwise, proceed to **Commit**.

## Commit
- Stage explicitly named files. Never `git add -A` or `git add .`.
- On a work Mac (`chezmoi execute-template '{{ .profile }}'`), show the diff and ask before committing: the commit publishes it, and that Mac holds the employer's things.
- Generate a focused commit message in the existing repo style: short imperative subject, body explaining the WHY (not the WHAT) in 1-2 sentences. Skim `git log --oneline -10` if you're unsure of tone.
- Do **not** add a `Co-Authored-By: Claude` or `🤖 Generated with Claude Code` trailer — attribution is intentionally disabled globally (`attribution.commit: ""` in `Claude-settings.json`). Keep the message clean.
- The repo's post-commit hook (`.githooks/post-commit`) pushes right after the commit. Still run `git -C ~/.local/share/chezmoi push` and confirm it reports up to date, so a push the hook couldn't make (offline, rejected) doesn't go unnoticed.

## Post-commit apply (always)
After every successful push, apply as in step 4 above to converge the local machine to the committed state. `chezmoi status --include=scripts` lists the scripts that are still due (e.g. after a new tool in the mise config or a new package in `.chezmoidata.yaml`): run those the change caused, and name the rest.

- Report the new commit SHA and a one-line summary of what landed.
