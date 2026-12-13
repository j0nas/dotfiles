#!/bin/bash
# Tile the windows on the focused AeroSpace workspace side by side, in equal
# widths, whatever layout the workspace has drifted into.
#
# AeroSpace keeps a workspace's layout and nesting for good, even after its
# last window closes, and with a single window every layout looks the same. A
# layout set once (an accordion, a vertical split, containers left nested by
# moving windows around) shows up much later, when another window arrives and
# opens full-size or squeezed in. This flattens the tree, sets the root to
# horizontal tiles and evens out the widths. Floating windows stay floating.
#
# It first re-syncs hidden apps. AeroSpace moves a hidden app's windows out of
# the tiles, but it can lose track of the hide: LM Studio, hidden with Cmd+H,
# once kept its tile as an empty gap, and refreshes didn't fix it. Showing the
# app and hiding it again makes AeroSpace see the hide. Only an app that is
# hidden while its window still holds a tile is touched, so a normal run does
# nothing here, and when it does, that app's windows flash for half a second.
#
# Tinycast runs it as the custom command "Tile Windows", which
# run_onchange_after_setup-tinycast adds to its store.

set -e
export PATH="/opt/homebrew/bin:/usr/bin:/bin:$PATH"

workspace="$(aerospace list-workspaces --focused)"

# "<window-id> <pid>" for each window holding a tile on this workspace.
tiled="$(aerospace list-windows --workspace "$workspace" --format '%{window-id} %{app-pid} %{window-layout}' |
  awk '$3 ~ /_(tiles|accordion)$/ { print $1, $2 }')"

if [ -n "$tiled" ]; then
  # Shows and re-hides each of these apps that is hidden, and prints its pid.
  # NSRunningApplication is the hidden flag AeroSpace reads, and needs no
  # Automation permission, unlike System Events.
  # shellcheck disable=SC2046 # one argument per pid
  cycled="$(osascript -l JavaScript - $(awk '{ print $2 }' <<<"$tiled" | sort -u) <<'EOF'
ObjC.import('AppKit');
function run(pids) {
  const hidden = pids
    .map(p => ({ pid: p, app: $.NSRunningApplication.runningApplicationWithProcessIdentifier(Number(p)) }))
    .filter(it => !it.app.isNil() && it.app.hidden);
  if (hidden.length === 0) return '';
  hidden.forEach(it => it.app.unhide);
  delay(0.5);
  hidden.forEach(it => it.app.hide);
  return hidden.map(it => it.pid).join(' ');
}
EOF
  )"

  # Wait up to two seconds for AeroSpace to take those windows out of the
  # tiles, so the steps below lay out only the windows that show.
  if [ -n "$cycled" ]; then
    stale="$(for pid in $cycled; do awk -v pid="$pid" '$2 == pid { print $1 }' <<<"$tiled"; done)"
    for _ in $(seq 20); do
      left=0
      for id in $stale; do
        aerospace list-windows --workspace "$workspace" --format '%{window-id} %{window-layout}' |
          grep -Eqx "$id .*_(tiles|accordion)" && left=1
      done
      [ "$left" = 0 ] && break
      sleep 0.1
    done
  fi
fi

aerospace flatten-workspace-tree
aerospace layout --root h_tiles
aerospace balance-sizes
