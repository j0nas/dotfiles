#!/bin/bash
# Set up a Mac from nothing, or re-apply on one already set up. Run it with
#   /bin/bash -c "$(curl -fsSL <raw url of this file>)"
# and never `curl … | bash`: piped, stdin is this script, so Homebrew's installer
# sees no terminal, goes non-interactive and can't ask for the sudo password.
set -euo pipefail

echo "==> Setting up dotfiles..."

# Both steps that need sudo are one-time, so a Mac already set up can do without.
if [[ ! -f /etc/pam.d/sudo_local || ! -x /opt/homebrew/bin/brew ]] && [[ " $(id -Gn "$(id -un)") " != *" admin "* ]]; then
  echo "This account isn't an administrator, which Homebrew needs. Get admin rights (on a company Mac from IT or its self-service app), then run this again." >&2
  exit 1
fi

# Touch ID for sudo: the prompt is a system dialog, so sudo also works where
# there is no terminal (an apply from an agent or an app). sudo_local survives
# system updates, and Apple's /etc/pam.d/sudo already includes it.
if [[ ! -f /etc/pam.d/sudo_local ]]; then
  echo "==> Enabling Touch ID for sudo (one password prompt, then never again)..."
  echo "auth       sufficient     pam_tid.so" | sudo tee /etc/pam.d/sudo_local > /dev/null
fi

# Homebrew's installer also installs Apple's command line tools, and with them
# the git that the clone below needs.
if [[ ! -x /opt/homebrew/bin/brew ]]; then
  echo "==> Installing Homebrew..."
  /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
fi
# The apply's scripts inherit this PATH. They call brew and what it installs
# (code) by name, and a new Mac has no login shell that set it up yet.
eval "$(/opt/homebrew/bin/brew shellenv)"
export PATH="$HOME/.local/bin:$PATH"

# age has to exist before chezmoi starts: chezmoi picks its age when it launches,
# and the one built in can't decrypt with an SSH key.
command -v age > /dev/null || brew install age

# mise runs chezmoi here and manages it from the first apply on.
if ! command -v mise > /dev/null; then
  echo "==> Installing mise..."
  curl -fsSL https://mise.run | sh
fi
chezmoi() { mise exec chezmoi@latest -- chezmoi "$@"; }

# The first apply replaces these without asking, and a company Mac may have lines
# of its own in them.
if [[ ! -d "$HOME/.local/share/chezmoi/.git" ]]; then
  kept=""
  for f in "$HOME/.zshrc" "$HOME/.zshenv" "$HOME/.gitconfig"; do
    if [[ -e "$f" && ! -e "$f.before-dotfiles" ]]; then
      cp -p "$f" "$f.before-dotfiles"
      kept="$kept ${f##*/}"
    fi
  done
  [[ -z "$kept" ]] || echo "==> Copied$kept to <name>.before-dotfiles in $HOME, since the apply replaces them."
fi

echo "==> Applying dotfiles..."
# `init --apply` doesn't pull when the source already exists; `update` does.
# Its --init rewrites the config from the saved answers and asks for any that a
# first run cancelled at a question left out.
# DOTFILES_REPO: another repo or a local path, for testing (CI uses it).
# --keep-going: the packages install before any dotfile is written, and chezmoi
# otherwise stops at the first error, so one app that a company network or its
# security software blocks would leave the Mac with no shell config and no tools.
# A script that failed doesn't count as done: the next apply runs it again.
if [[ -d "$HOME/.local/share/chezmoi/.git" ]]; then
  chezmoi update --init --keep-going || failed=1
else
  chezmoi init --apply --keep-going "${DOTFILES_REPO:-j0nas}" || failed=1
fi

echo
# chezmoi exits 0 when a question is cancelled with Ctrl-C or Esc. With no config
# written, that or a failed clone, nothing was applied.
if [[ ! -f "$HOME/.config/chezmoi/chezmoi.toml" ]]; then
  echo "==> Nothing was applied: see above, or a question was left unanswered. Run this again." >&2
  exit 1
fi
if [[ -n "${failed:-}" ]]; then
  echo "==> Not everything worked: see the lines above that start with 'chezmoi:'. The rest is in place. Run this again to retry, or 'chezmoi apply --keep-going' in a new terminal." >&2
  exit 1
fi
echo "==> Done. What's left to do by hand is in the README (New Mac checklist)."
