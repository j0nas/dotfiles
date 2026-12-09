#!/bin/bash
set -euo pipefail

# Default apps for file types. macOS hands mp3/m4a/wav/aiff to Music.app, and
# noTunes (run_onchange_after_setup-notunes) quits Music and opens Spotify in its
# place, so double-clicking an audio file used to land in Spotify. QuickTime
# Player plays a single file without importing it into a library.
#
# Writes the preference Launch Services keeps its handlers in, then restarts its
# daemon (lsd), which only reads it at launch. The API for this (NSWorkspace's
# setDefaultApplication, and the older one duti uses) asks "Use QuickTime Player
# or keep Music?" in a dialog per type, and the apply hangs until someone clicks.
# The format is undocumented, so CI checks the result (new-mac.yml).
#
# run_onchange: edit the list below and the next apply re-applies it.

domain=com.apple.LaunchServices/com.apple.launchservices.secure
app=com.apple.quicktimeplayerx
types='["public.mp3", "public.mpeg-4-audio", "com.microsoft.waveform-audio",
  "public.aiff-audio", "public.aifc-audio", "org.xiph.flac"]'

echo "==> Setting QuickTime Player as the default app for audio files"
# Into a variable first, so a step that fails can't import half a file.
handlers="$(defaults export "$domain" - | plutil -convert json -o - - |
  /usr/bin/jq --argjson types "$types" --arg app "$app" '
    .LSHandlers = [.LSHandlers[]? | select(.LSHandlerContentType | IN($types[]) | not)] + [
      $types[] | {
        LSHandlerContentType: .,
        LSHandlerRoleAll: $app,
        LSHandlerPreferredVersions: { LSHandlerRoleAll: "-" }
      }
    ]' | plutil -convert xml1 -o - -)"
defaults import "$domain" - <<< "$handlers"
killall lsd 2> /dev/null || true
