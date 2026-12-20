#!/bin/bash
# Sets up the Windows desktop as extra compute for this Mac's agents, over SSH: wake-on-LAN, WSL's
# limits, keepalive and shutdown after use (windows.ps1), then T3 Code and the build tools in WSL Ubuntu (wsl.sh).
# Run by hand, from this Mac. Safe to re-run: each step looks first and says what it changed.
#
# Needs SSH into the desktop and Ubuntu in WSL (the /stationary notes). The address, user and key are
# private: the "stationary" entry of ~/.claude/secrets/schedules.json. Sign-ins and the link to this
# Mac's T3 Code are the owner's to give; the end of the output says which are missing.
#
# The desktop isn't a chezmoi target: the dotfiles are Mac-only, and these files stay in the repo.
set -euo pipefail
cd "$(dirname "$0")"

conf="$HOME/.claude/secrets/schedules.json"
[ -r "$conf" ] || { echo "setup: $conf is missing, so this Mac has no access to the desktop" >&2; exit 1; }
user="$(jq -r .stationary.user "$conf")"
key="$(jq -r .stationary.key "$conf")"
host=""
for h in $(jq -r '.stationary.hosts[]' "$conf"); do
  if nc -z -G 3 "$h" 22 2>/dev/null; then host="$h"; break; fi
done
[ -n "$host" ] || { echo "setup: the desktop doesn't answer; turn it on first (stationary wake)" >&2; exit 1; }
remote() { ssh -i "${key/#\~/$HOME}" -o BatchMode=yes -o ConnectTimeout=8 "$user@$host" "$@"; }

# Scripts go over stdin: cmd.exe, the remote shell, cuts a command line at 8,191 characters. PowerShell
# reads a redirected stdin into $input itself; [Console]::In competes with that and can hang.
bootstrap='$ProgressPreference="SilentlyContinue"; & ([ScriptBlock]::Create(@($input) -join "`n"))'
echo "== Windows"
{
  echo "\$tasks = @{}"
  for f in *.xml; do printf "\$tasks['%s'] = @'\n%s\n'@\n" "${f%.xml}" "$(cat "$f")"; done
  printf "\$idleScript = @'\n%s\n'@\n" "$(cat idle-off.ps1)"
  cat windows.ps1
} | remote "powershell -NoProfile -EncodedCommand $(printf %s "$bootstrap" | iconv -f UTF-8 -t UTF-16LE | base64 | tr -d '\n')"

echo "== WSL Ubuntu"
# The server gets the version of this Mac's app: T3 Code wants linked machines on the same one.
{
  printf 't3_version=%q\n' "$(t3 --version | tr -dc '0-9.')"
  printf "cargo_config=\$(cat <<'CONFIG'\n%s\nCONFIG\n)\n" "$(cat ../dot_cargo/config.toml)"
  cat wsl.sh
} | remote "wsl.exe -d Ubuntu --cd ~ -- bash -s"
