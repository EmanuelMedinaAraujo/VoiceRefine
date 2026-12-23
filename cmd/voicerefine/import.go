package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/EmanuelMedinaAraujo/VoiceRefine/internal/clip"
)

// importClip saves a dictation another program made: its audio file, and the text on stdin. T3 Code's
// cloud dictation comes in this way, through t3code/hook.cjs.
//
//	voicerefine import --engine <name> --model <name> [--language en] [--trigger t3code] [--app class] <wav> < text
func (a *App) importClip(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	engine := fs.String("engine", "", "what wrote the text")
	model := fs.String("model", "", "that engine's model")
	language := fs.String("language", "en", "the spoken language")
	trigger := fs.String("trigger", "import", "where the dictation came from")
	app := fs.String("app", "", "window class of the program; F5 and Shift+F5 work while its window is in front")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 || *engine == "" || *model == "" {
		return errUsage
	}
	data, err := io.ReadAll(a.In)
	if err != nil {
		return err
	}
	text := string(data)
	if strings.TrimSpace(text) == "" {
		return nil // like a take without text: nothing to save
	}
	wav, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	pcm, err := clip.DecodeWAV(wav)
	if err != nil {
		return fmt.Errorf("%s: %w", fs.Arg(0), err)
	}
	length := clip.RawDuration(int64(len(pcm)))
	window := a.windowOf(*app)

	return a.locked(func() (err error) {
		now := a.Now()
		started := now.Add(-length)
		dir, err := a.Store.New(started)
		if err != nil {
			return err
		}
		defer func() {
			if err != nil {
				os.RemoveAll(dir)
			}
		}()
		if err := clip.WriteFileAtomic(filepath.Join(dir, clip.AudioFile), clip.EncodeWAV(pcm)); err != nil {
			return err
		}
		if err := clip.WriteFileAtomic(filepath.Join(dir, clip.TranscribedFile), []byte(text)); err != nil {
			return err
		}
		if err := clip.WriteInfo(dir, clip.Info{
			Status:    clip.Untouched,
			Time:      started,
			Length:    length,
			Language:  *language,
			Engine:    *engine,
			Model:     *model,
			PowerMode: a.Vox.PowerMode(),
			Trigger:   *trigger,
		}); err != nil {
			return err
		}
		return a.saveLast(&Last{Dir: dir, InApp: text, Window: window, TypedAt: now, Imported: true})
	})
}

// windowOf is the focused window's address if that window belongs to the program class, and ""
// otherwise: the dictation came from elsewhere, for example T3 Code on the phone.
func (a *App) windowOf(class string) string {
	out, err := a.Command("", "hyprctl", "activewindow", "-j")
	if err != nil || class == "" {
		return ""
	}
	var w struct {
		Address string `json:"address"`
		Class   string `json:"class"`
	}
	if json.Unmarshal([]byte(out), &w) != nil || w.Class != class {
		return ""
	}
	return w.Address
}
