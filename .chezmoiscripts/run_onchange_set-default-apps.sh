#!/bin/bash
set -e

# Default apps for file types. macOS hands mp3/m4a/wav/aiff to Music.app, and
# noTunes (run_onchange_after_setup-notunes) quits Music and opens Spotify in its
# place, so double-clicking an audio file used to land in Spotify. QuickTime
# Player plays a single file without importing it into a library.
#
# Uses NSWorkspace through `swift` (Xcode command line tools, which setup.sh's
# Homebrew install brings) instead of a third-party tool like duti. Setting a
# file type's handler shows no confirmation prompt (only URL schemes do).
#
# run_onchange: edit the list below and the next apply re-applies it.

echo "==> Setting QuickTime Player as the default app for audio files"
swift - <<'EOF'
import AppKit
import UniformTypeIdentifiers

let app = URL(fileURLWithPath: "/System/Applications/QuickTime Player.app")
let types = [
  "public.mp3", "public.mpeg-4-audio", "com.microsoft.waveform-audio",
  "public.aiff-audio", "public.aifc-audio", "org.xiph.flac",
]
var failed = false
for id in types {
  guard let type = UTType(id) else { print("   unknown type \(id), skipped"); continue }
  let done = DispatchSemaphore(value: 0)
  NSWorkspace.shared.setDefaultApplication(at: app, toOpen: type) { error in
    if let error { print("   \(id): \(error.localizedDescription)"); failed = true }
    done.signal()
  }
  done.wait()
}
exit(failed ? 1 : 0)
EOF
