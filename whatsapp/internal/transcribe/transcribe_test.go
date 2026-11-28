package transcribe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standIns writes an ffmpeg and a whisper-cli that record how they were
// run, and a model file: the real ones are not on every machine that runs
// the tests, and a test must not take the machine's CPU for a minute.
func standIns(t *testing.T) (*Whisper, string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "ran")
	ffmpeg := filepath.Join(dir, "ffmpeg")
	cli := filepath.Join(dir, "whisper-cli")
	// ffmpeg writes its last argument, the wav; whisper-cli says words,
	// with a blank line and one of whisper's marks around them.
	if err := os.WriteFile(ffmpeg, []byte("#!/bin/sh\necho \"ffmpeg $*\" >> "+log+"\nfor a; do last=$a; done\nprintf wav > \"$last\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// As the real one: its own lines on stderr, the words on stdout.
	if err := os.WriteFile(cli, []byte("#!/bin/sh\necho \"whisper-cli $*\" >> "+log+"\necho 'load_backend: loaded CPU backend from /usr/lib/libggml-cpu.so' >&2\nprintf '\\n [MUSIC]\\n o pedido chegou\\n amanhã eu pago\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	models := filepath.Join(dir, "models")
	if err := os.MkdirAll(models, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, ModelName), []byte("lmgg"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &Whisper{Dir: models, Bin: cli, FFmpeg: ffmpeg}, log
}

// TestAVoiceMessageIsTranscribedLightly: the audio is converted by ffmpeg
// to what whisper reads, and whisper-cli runs on the small model, in
// Portuguese, on two threads, at the lowest priority; its marks and blank
// lines are left out of the words, and the customer's sound is not left on
// the disk. If it regresses, transcribing takes the owner's laptop, or
// leaves a customer's voice in /tmp.
func TestAVoiceMessageIsTranscribedLightly(t *testing.T) {
	w, log := standIns(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	text, err := w.Transcribe(context.Background(), []byte("OggS…"))
	if err != nil {
		t.Fatal(err)
	}
	if text != "o pedido chegou amanhã eu pago" {
		t.Errorf("the words are %q", text)
	}
	ran, _ := os.ReadFile(log)
	for _, want := range []string{"-ar 16000 -ac 1", "-m " + w.ModelPath(), "-l pt", "-t 2"} {
		if !strings.Contains(string(ran), want) {
			t.Errorf("ran without %q:\n%s", want, ran)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left in the temporary directory: %v", left)
	}
}

// TestNothingRunsWhenSomethingIsMissing: with the model not downloaded, a
// transcription is refused and says what to do, without running anything.
// If it regresses, the owner gets whisper's own error about a file, or
// nothing.
func TestNothingRunsWhenSomethingIsMissing(t *testing.T) {
	w, log := standIns(t)
	_ = os.Remove(w.ModelPath())
	_, err := w.Transcribe(context.Background(), []byte("OggS…"))
	if !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), "transcribe-setup") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("something ran with the model missing")
	}
}
