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
# Tinycast runs it as the custom command "Tile Windows", which
# run_onchange_after_setup-tinycast adds to its store.

set -e
export PATH="/opt/homebrew/bin:/usr/bin:/bin:$PATH"

aerospace flatten-workspace-tree
aerospace layout --root h_tiles
aerospace balance-sizes
