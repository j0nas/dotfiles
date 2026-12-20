#!/bin/bash
# The WSL half of setup.sh, which sends it over SSH with $t3_version and $cargo_config in front.
set -euo pipefail
: "${t3_version:?}" "${cargo_config:?}"
export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" TERM=dumb
fetch="$(mktemp)"
trap 'rm -f "$fetch"' EXIT

command -v mise >/dev/null || { curl -fsSL https://mise.run -o "$fetch"; sh "$fetch"; }
command -v claude >/dev/null || { curl -fsSL https://claude.ai/install.sh -o "$fetch"; bash "$fetch"; }

# Build tools every project here may use; a project's own come from its mise.toml.
if [ ! -e ~/.config/mise/conf.d/offload.toml ]; then
  mkdir -p ~/.config/mise/conf.d
  printf '%s\n' '# Written by stationary/setup.sh in the dotfiles.' '[tools]' 'sccache = "latest"' > ~/.config/mise/conf.d/offload.toml
  mise install sccache
fi
if [ ! -e ~/.cargo/config.toml ]; then
  mkdir -p ~/.cargo
  printf '%s\n' "$cargo_config" > ~/.cargo/config.toml
  echo "cargo: config written"
fi

# T3's installer checks the download against the release's checksums.
have="$(t3 --version 2>/dev/null | tr -dc '0-9.' || true)"
if [ -z "$have" ]; then
  curl -fsSL https://t3.codes/install.sh -o "$fetch"
  T3CODE_VERSION="$t3_version" sh "$fetch"
  t3 service install
  t3 environment name Stationary
elif [ "$have" != "$t3_version" ]; then
  echo "T3 Code: $have here, $t3_version on the Mac. When no agent is running here: t3 update $t3_version --yes"
fi
systemctl --user is-active --quiet t3code || t3 service install

# Whoever gets into the T3 account could otherwise control this machine. The server rereads the file when
# it changes. A new device shows a code, approved here with: t3 auth connect-device approve <code>
settings=~/.t3/userdata/settings.json
if ! grep -q '"requireConnectDeviceApproval": *true' "$settings"; then
  python3 - "$settings" <<'SET'
import json, os, sys
path = sys.argv[1]
with open(path) as f:
    settings = json.load(f)
settings["requireConnectDeviceApproval"] = True
with open(path + ".new", "w") as f:
    json.dump(settings, f, indent=2)
os.chmod(path + ".new", os.stat(path).st_mode & 0o777)
os.replace(path + ".new", path)
SET
  echo "T3 Code: new devices now need approval"
fi

# For idle-off.ps1: prints "idle" when no agent runs (T3 Code keeps their processes in one cgroup and
# they end with the agent) and WSL as a whole uses under 5% of its CPU, which covers detached jobs.
cat > ~/.local/bin/stationary-busy <<'BUSY'
#!/bin/bash
# Written by stationary/setup.sh in the dotfiles.
agents="/sys/fs/cgroup/user.slice/user-$UID.slice/user@$UID.service/app.slice/app-t3code.slice/app-t3code-agents.slice"
[ -z "$(find "$agents" -name cgroup.procs -exec cat {} + 2>/dev/null)" ] || { echo busy; exit; }
sample() { awk 'NR == 1 { idle = $5 + $6; for (i = 2; i <= NF; i++) all += $i; print idle, all }' /proc/stat; }
read -r idle0 all0 < <(sample)
sleep 10
read -r idle1 all1 < <(sample)
busy=$((100 - 100 * (idle1 - idle0) / (all1 - all0)))
if [ "$busy" -lt 5 ]; then echo idle; else echo busy; fi
BUSY
chmod +x ~/.local/bin/stationary-busy

# Claude's rules, commands and skills are links into a plain clone of the dotfiles. Only links that
# exist are kept up; new ones are added by hand, since many are for the Mac alone.
repo=~/.local/share/chezmoi
if [ -d "$repo" ]; then git -C "$repo" pull -q --ff-only; else git clone -q https://github.com/j0nas/dotfiles.git "$repo"; fi
find ~/.claude/rules ~/.claude/commands ~/.claude/skills -maxdepth 1 -xtype l -print -delete 2>/dev/null || true

missing() { echo "SIGN IN: $1"; }
gh auth status >/dev/null 2>&1 || missing "GitHub: gh auth login"
grep -q '"loggedIn": true' < <(claude auth status 2>/dev/null) || missing "Claude Code: claude auth login"
grep -q '"linked": true' < <(t3 connect status --json 2>/dev/null) ||
  missing "T3 Connect: t3 connect --for <the Mac app's account>, approve in the app, then link Stationary there"
echo "done"
