# VoiceRefine

Collects my own dictation audio together with its transcript, with no extra effort while dictating, so the pairs can later fine-tune a speech-to-text model for personal use.

The dictations come from [T3 Code](https://github.com/pingdotgg/t3code) with ElevenLabs as the speech provider. T3 Code keeps neither the audio nor the text, so a small hook in its server saves both. Fine-tuning itself is a later, manual step and not part of this repository yet.

Recordings and transcripts stay in a folder on this laptop and are never committed here. There is no backup of them.

## What gets saved

Each dictation gets one folder, for example `~/.local/share/voicerefine/2026/12/22/rec001/`:

| File | Content |
|---|---|
| `audio.wav` | 16 kHz mono, about 115 MB per hour of speech |
| `info.txt` | status, time, length, language, engine, model and trigger |
| `transcribed.txt` | the text the model wrote |
| `corrected.txt` | only when the text was fixed |

The status says what the text is worth as a label:

- `verified`: checked and right.
- `corrected`: checked and fixed; the right text is in `corrected.txt`.
- `untouched`: not checked, so not a label. Every new clip starts like this, and nothing that is installed changes it.

### Clips from Voxtype

Until 22 December 2026 VoiceRefine also recorded dictation with [Voxtype](https://voxtype.io), and had keys to accept or fix the last dictation. Those clips have `trigger: push-to-talk`, and all `verified` and `corrected` labels so far are theirs. The program is still here but not installed, see [Not in use](#not-in-use).

Their `info.txt` has more lines, and so do the T3 Code clips of 22 December that the old program saved: the power mode, whether Voxtype first had to load its model (`woke_up`) and where in the audio it started to listen (`listen_at_s`), whether it cut the clip at its 60 s limit (`cut_at_limit`), and whether the fix window was opened (`fix_opened`).

## How it works

- **How it loads:** the systemd user unit `voicerefine-t3code.path` notices when T3 Code's server starts and runs `t3code/attach`. That asks the server's Node to open its debugger on localhost (SIGUSR1), loads `t3code/hook.cjs`, and closes the debugger about half a second later. T3 Code's files are not changed, so its updates do not undo it.
- **What it sees:** the hook listens on Node's `undici:request:*` diagnostics channels and copies only requests to ElevenLabs' speech-to-text address. It cannot change or delay them. It ignores the API key.
- **Which text:** `transcribed.txt` is what ElevenLabs returned. T3 Code removes filler words and applies its own word list after that, so the message box can show a different text.
- **Not saved:** T3 Code's local models, its other cloud providers, and m4a recordings from its phone app. There is no private key: every ElevenLabs dictation is saved.
- **Leaving these clips out:** they are the ones with `engine: elevenlabs` in `info.txt`. ElevenLabs' [use policy](https://elevenlabs.io/use-policy) forbids training on its output without permission.

If the hook cannot load, a notification says so. If T3 Code changes how it calls ElevenLabs, clips stop without a report.

## Install

Needs `jq`. The hook runs on the Node inside T3 Code.

```
./install.sh     # install the hook and load it now and at each start of T3 Code
./uninstall.sh   # undo it; the saved dictations stay in ~/.local/share/voicerefine
```

## Not in use

Kept in the repository, but not installed since 22 December 2026:

- **The Voxtype side** (`cmd/`, `internal/`, `shell/`, `setup/*check*`): a Go program that recorded around Voxtype, with F5 to fix and Shift+F5 to accept the last dictation. `./install-voxtype.sh` turns it on again, `./uninstall-voxtype.sh` off. It needs Go, `wtype`, `wl-copy` and Voxtype set up by [voxtype-bench](https://github.com/EmanuelMedinaAraujo/voxtype-bench), whose key block uses it as soon as `~/.local/bin/voicerefine` exists. `voicerefine help` lists its commands.
- **F5 and Shift+F5 for T3 Code:** they work on clips saved through `voicerefine import`. The hook now saves clips itself, so it would have to call that command again.
- **The Windows app** (`win/`): dictation and saving in a single `VoiceRefine.exe`, see [win/README.md](win/README.md).
- **The measurement** (`experiments/capture-lag/`) that chose the recorder design.

The full description of the Voxtype side is in this README at commit `eb281b6`.

## Development

```
node --test t3code/hook.test.mjs   # the hook
go test ./...                      # the hook and everything not in use
```

After a change, run `./install.sh` and restart T3 Code: a running server keeps the hook it already loaded.
