package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EmanuelMedinaAraujo/VoiceRefine/internal/clip"
)

const t3Window = "com.t3tools.T3Code"

func (r *rig) importText(text string, wav []byte) error {
	r.t.Helper()
	path := filepath.Join(r.t.TempDir(), "in.wav")
	if err := os.WriteFile(path, wav, 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.a.In = strings.NewReader(text)
	return r.a.importClip([]string{"--engine", "elevenlabs", "--model", "scribe_v3", "--trigger", "t3code", "--app", t3Window, path})
}

func twoSeconds() []byte { return clip.EncodeWAV(make([]byte, 2*2*clip.SampleRate)) }

func TestImportSavesAnUntouchedClip(t *testing.T) {
	r := newRig(t)
	r.class = t3Window
	if err := r.importText("Um, hello.", twoSeconds()); err != nil {
		t.Fatal(err)
	}
	saved := r.saved()
	if len(saved) != 1 {
		t.Fatalf("%d clips saved, want 1", len(saved))
	}
	dir, info := saved[0].Dir, saved[0].Info
	if text, _ := clip.ReadText(dir, clip.TranscribedFile); text != "Um, hello." {
		t.Fatalf("transcribed.txt = %q", text)
	}
	if info.Status != clip.Untouched || info.Engine != "elevenlabs" || info.Model != "scribe_v3" ||
		info.Language != "en" || info.Trigger != "t3code" || info.Length != 2*time.Second {
		t.Fatalf("info = %+v", info)
	}
	if audio, _ := os.ReadFile(filepath.Join(dir, clip.AudioFile)); string(audio) != string(twoSeconds()) {
		t.Fatal("audio.wav differs from the imported audio")
	}
}

func TestAnImportedClipIsAcceptedWithTheTextShown(t *testing.T) {
	r := newRig(t)
	r.class = t3Window
	r.importText("Um, hello.", twoSeconds())
	if err := r.a.acceptKey(nil); err != nil {
		t.Fatal(err)
	}
	if s := r.saved()[0].Info.Status; s != clip.Verified {
		t.Fatalf("status = %s, want verified", s)
	}
	if len(r.notified) != 1 || !strings.Contains(r.notified[0], "Um, hello.") {
		t.Fatalf("notified %q, want the accepted text", r.notified)
	}
}

// T3 Code may have cleaned the text up, so deleting it by its length would hit other text.
func TestAFixOfAnImportedClipNeverTypes(t *testing.T) {
	r := newRig(t)
	r.class = t3Window
	r.importText("Um, helo.", twoSeconds())
	r.a.In = strings.NewReader("Hello.")
	if err := r.a.fix([]string{r.saved()[0].Dir}); err != nil {
		t.Fatal(err)
	}
	if len(r.typed) != 0 || r.clipboard != "Hello." {
		t.Fatalf("typed %q, clipboard %q; want only the clipboard", r.typed, r.clipboard)
	}
	if s := r.saved()[0].Info.Status; s != clip.Corrected {
		t.Fatalf("status = %s, want corrected", s)
	}
}

func TestAnImportFromAnotherWindowIsSavedButNotFixable(t *testing.T) {
	r := newRig(t)
	r.class = "firefox"
	r.importText("Hello.", twoSeconds())
	r.a.acceptKey(nil)
	if saved := r.saved(); len(saved) != 1 || saved[0].Info.Status != clip.Untouched {
		t.Fatalf("saved = %+v, want one untouched clip", saved)
	}
}

func TestImportWithoutTextOrWithForeignAudioLeavesNothing(t *testing.T) {
	r := newRig(t)
	if err := r.importText(" \n", twoSeconds()); err != nil {
		t.Fatal(err)
	}
	if err := r.importText("Hello.", []byte("not audio")); err == nil {
		t.Fatal("no error for audio that is not a WAV file")
	}
	if n := r.folders(); n != 0 {
		t.Fatalf("%d folders left", n)
	}
}

// The hook and the attach helper run in Node; see t3code/hook.test.mjs.
func TestT3CodeHook(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	bin := filepath.Join(t.TempDir(), "voicerefine")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cmd := exec.Command(node, "--test", "../../t3code/hook.test.mjs")
	cmd.Env = append(os.Environ(), "VOICEREFINE_BIN="+bin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestCheckReportsAT3CodeHookThatDidNotLoad(t *testing.T) {
	r := newRig(t)
	if got := r.a.wiringProblems(); len(got) != 0 {
		t.Fatalf("problems without a fault: %q", got)
	}
	r.failed = true
	if got := r.a.wiringProblems(); len(got) != 1 || !strings.Contains(got[0], "T3 Code") {
		t.Fatalf("problems = %q", got)
	}
}
