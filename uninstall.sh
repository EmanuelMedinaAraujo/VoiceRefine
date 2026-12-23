#!/bin/bash
# Undo ./install.sh. The saved dictations in ~/.local/share/voicerefine stay; delete them by hand.
set -uo pipefail

systemctl --user disable -q --now voicerefine-t3code.path 2>/dev/null
rm -f ~/.config/systemd/user/voicerefine-t3code.{service,path}
systemctl --user daemon-reload
rm -rf ~/.local/lib/voicerefine "$XDG_RUNTIME_DIR/voicerefine"
echo "VoiceRefine is removed. Your dictations stay in ~/.local/share/voicerefine."
echo "A running T3 Code keeps saving dictations until you restart it."
