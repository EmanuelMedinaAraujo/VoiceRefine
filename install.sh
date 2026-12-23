#!/bin/bash
# Save T3 Code's ElevenLabs dictations. No root needed. Run it again after a change; undo with
# ./uninstall.sh. T3 Code itself is not changed: the path unit loads the hook each time it starts.
set -euo pipefail
cd "$(dirname "$0")"

lib=~/.local/lib/voicerefine/t3code
units=~/.config/systemd/user

install -Dm644 t3code/hook.cjs t3code/attach.mjs -t "$lib"
install -Dm755 t3code/attach -t "$lib"
install -Dm644 setup/voicerefine-t3code.service setup/voicerefine-t3code.path -t "$units"
systemctl --user daemon-reload
systemctl --user enable -q --now voicerefine-t3code.path
# A T3 Code that is already running gets the hook now. One that has it keeps it until its next start.
systemctl --user start voicerefine-t3code.service
