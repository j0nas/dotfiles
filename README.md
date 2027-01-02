# dotfiles

Personal macOS config.

## Setup on a new Mac

```sh
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/j0nas/dotfiles/main/setup.sh)"
```

Run it exactly like that: piped into bash, Homebrew's installer has no terminal to ask for the password in. It installs Homebrew (and with it Apple's command line tools), age and mise, then applies this repo. It is safe to run again.

The apply replaces `~/.zshrc`, `~/.zshenv` and `~/.gitconfig` without asking. Before the first one, `setup.sh` copies each that exists to `<name>.before-dotfiles` beside it.

The first run asks two questions and remembers the answers (to change one, such as a mistyped email, `chezmoi edit-config`, then `chezmoi init --apply`):

- **Profile**: `personal` gets everything. `work` leaves out the personal apps, scripts, Claude skills and rules, and personal settings: Claude Code's bypass-permissions mode, Spotlight turned off, the uninstall of undeclared Homebrew packages and VS Code extensions, and chezmoi's auto-commit and push. The personal lists are `personal:` in `.chezmoidata.yaml` and the profile block in `.chezmoiignore`; moving a line out of them brings that item to every Mac.
- **Work email** (work only): the global git email. The dotfiles repo keeps the personal one.

### New Mac checklist

What the script can't do:

1. On a Mac an employer has set up, move the lines you need from the `.before-dotfiles` copies into `~/.config/zsh/local.zsh` and `~/.config/git/config`. A proxy or certificate setting may be needed before the next step works.
2. Run `gh auth login`. Git uses it to push, and to clone private repos. With two GitHub accounts, run it once for each. It authorizes whichever account the browser is signed in to, so open the second one's link in a private window. The last login is the active account, and `gh auth switch` changes it. Git uses the active account everywhere except in this repo, which always pushes as `j0nas`.
3. Grant permissions in System Settings → Privacy & Security:
   - Accessibility, which macOS 27 calls System & App Protection Override: AeroSpace, Tinycast. Open AeroSpace once to be asked; from then on it starts at login. Tinycast asks in its first-run window, once you confirm that it and SwiftBar may be opened.
   - Full Disk Access: Tinycast (file search), and the terminal app you run `chezmoi apply` from (cursor size and colour). After granting the terminal, run `bash ~/.local/share/chezmoi/.chezmoiscripts/run_onchange_macos-defaults.sh` in it, since the apply already skipped that part.
4. Log out and back in. Key repeat and the Spaces setting only apply then.
5. Sign in: `claude` (then `/login`), iCloud (the Obsidian vault comes with it, plugins included), Brave and the other apps.
6. Personal Macs: secrets (`~/.claude/secrets`) are skipped on a Mac that can't decrypt them. To add this one, run `ssh-keygen -t ed25519` and follow the header of `.age-recipients` on a Mac that can.
7. Personal Macs: Fusion 360 comes from Autodesk and HueForge from its store; `chezmoi apply` then installs HueForge from the zip in `~/Downloads`. In SolidCraft, tick Preferences → Assistant → "Let AI agents connect" so Claude drives the open window instead of a headless session.
8. Personal Macs, Epson ET-8550: install the Drivers and Utilities Combo Package from [epson.com](https://epson.com/Support/Printers/All-In-Ones/ET-Series/Epson-ET-8550/s/SPT_C11CJ21201). Epson's CDN blocks scripts. AirPrint alone breaks ICC profiles and custom paper sizes, and Epson Print Layout needs the driver.
9. The Mac at the G9 desk: `dot_config/g9-desk/README.md`.

## How it's wired

[chezmoi](https://www.chezmoi.io/) owns the dotfiles. This repo is the source, cloned to `~/.local/share/chezmoi`; files prefixed `dot_` map to `~/.*`, and `chezmoi apply` writes them.

[mise](https://mise.jdx.dev/) owns CLI tools (`dot_config/mise/config.toml`), chezmoi included. They upgrade weekly within their pins, to releases at least 7 days old. Claude Code uses Anthropic's installer, so its own updater works.

Homebrew apps and VS Code extensions are listed in `.chezmoidata.yaml`. Both lists are declarative: on a personal Mac the weekly apply uninstalls what isn't on them.

VS Code and Tinycast rewrite their own settings files. On a personal Mac those are symlinks to `Code-settings.json` and `Tinycast-settings.json`, so a change made in the app is a change to the repo. On a work Mac they are ordinary files. The first apply writes every key in the repo's copy into them; a later one writes only the keys whose value changed in the repo since, so your other changes there stay. A key removed from the repo stays too. Leave VS Code's Settings Sync off on a work Mac: it would carry that Mac's settings to a personal one, where the file is in this repo.

zsh plugins are pinned, checksummed archives in `.chezmoiexternal.toml`.

## Daily use

| Task | How |
|---|---|
| Try a tool once | `brew install <x>` or `mise x <tool> -- <cmd>`; the weekly apply removes it (on a work Mac, `brew uninstall` it yourself). |
| Bring something personal to a work Mac | Move its line out of `personal:` in `.chezmoidata.yaml` or the profile block in `.chezmoiignore`, commit, then `chezmoi update` on the work Mac. |
| An apply stops because something can't be installed | `chezmoi apply --keep-going` does the rest. To leave a blocked app off a work Mac, move its line under `personal:` in `.chezmoidata.yaml`. |
| Keep an app or VS Code extension | Add it to `.chezmoidata.yaml` → `chezmoi apply`. |
| Add a CLI tool | `mise use -g <tool>@latest`, then commit `dot_config/mise/config.toml`. |
| Let Claude use SolidCraft in a project | `cd <project> && claude mcp add solidcraft -- /Applications/SolidCraft.app/Contents/MacOS/solidcraft-cli mcp`, then start a new session. Not global, since it adds 1,600 tokens to every session. |
| Add a zsh plugin | Add its archive URL + sha256 to `.chezmoiexternal.toml`, source it at the end of `dot_zshrc` → `chezmoi apply`. |
| Pull a dotfile in | `chezmoi add ~/.foo` (`--template` if it has personal data). |
| Edit a managed dotfile | `chezmoi edit ~/.foo`, or edit it under `~/.local/share/chezmoi/`. |
| Push changes | `git commit` in the source dir; the post-commit hook pushes. A work Mac commits nothing on its own, so commit what `chezmoi add` or `edit` changed there. |
| Add a shell or git line for one Mac only | Shell: `~/.config/zsh/local.zsh`. Git: `~/.config/git/config`, where `~/.gitconfig` wins on a setting both have. Neither is managed. |
| Change a shared VS Code or Tinycast setting from a work Mac | Edit `Code-settings.json` or `Tinycast-settings.json` in the source dir → `chezmoi apply` → commit. Changing it in the app affects that Mac only, and lasts until the repo's value for that key changes. |
