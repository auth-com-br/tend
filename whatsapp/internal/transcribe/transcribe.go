// Package transcribe turns a voice message into text, on this machine:
// whisper.cpp's whisper-cli (Ubuntu's whisper.cpp package) with a small
// model, its audio converted by ffmpeg.
//
// The owner's laptop must not be brought to a halt by it, so it is run as
// lightly as it can be: the base model, quantized (some 60 MB on disk, a
// couple of hundred in memory while it runs, nothing after); at the lowest
// priority (nice 19); on two threads; one message at a time, the next
// waiting for it; and only when somebody asks — the owner in tend-desktop,
// or an agent reading a chat (audio.transcribe) — never for every message
// that arrives. The words are kept, so a message is transcribed once.
package transcribe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ModelName is the model used: whisper's base, quantized to 5 bits — the
// owner chose base, for Portuguese good enough at a weight the laptop takes.
const ModelName = "ggml-base-q5_1.bin"

// ModelURL is where it is downloaded from: whisper.cpp's own models.
const ModelURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/" + ModelName

// Threads is how many CPU threads a transcription takes: two, so the
// machine stays usable while it runs.
const Threads = 2

// Language is what the audio is assumed to be in: the owner's customers
// speak Portuguese, and naming it spares whisper the guess, and its errors.
const Language = "pt"

// Whisper runs whisper-cli. The zero value looks for it on the PATH and for
// the model in Dir.
type Whisper struct {
	// Dir is where the model is kept.
	Dir string
	// Bin and FFmpeg are the programs, found on the PATH when empty.
	Bin, FFmpeg string

	mu sync.Mutex // one transcription at a time
}

// DefaultDir is where the model is kept: tend's data directory, not the
// conversations' — it is not the owner's customers', and unlinking does
// not erase it.
func DefaultDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "tend", "whisper")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "tend", "whisper")
}

// ModelPath is where the model is, or will be.
func (w *Whisper) ModelPath() string { return filepath.Join(w.Dir, ModelName) }

// Missing is what is not there yet, in words the owner can act on; empty
// when everything is.
func (w *Whisper) Missing() []string {
	var out []string
	if _, err := w.bin("whisper-cli", w.Bin); err != nil {
		out = append(out, "whisper.cpp: sudo apt install whisper.cpp")
	}
	if _, err := w.bin("ffmpeg", w.FFmpeg); err != nil {
		out = append(out, "ffmpeg: sudo apt install ffmpeg")
	}
	if _, err := os.Stat(w.ModelPath()); err != nil {
		out = append(out, "the model: tend whatsapp transcribe-setup (downloads "+ModelName+", about 60 MB)")
	}
	return out
}

func (w *Whisper) bin(name, given string) (string, error) {
	if given != "" {
		return given, nil
	}
	return exec.LookPath(name)
}

// ErrNotReady is a transcription asked for with something missing.
var ErrNotReady = errors.New("transcribing is not set up")

// Transcribe is the words of a voice message (Ogg/Opus, as WhatsApp sends
// it). It waits for any transcription running before it.
func (w *Whisper) Transcribe(ctx context.Context, audio []byte) (string, error) {
	if missing := w.Missing(); len(missing) > 0 {
		return "", fmt.Errorf("%w: %s", ErrNotReady, strings.Join(missing, "; "))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}

	dir, err := os.MkdirTemp("", "tend-transcribe")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir) // the sound is a customer's: not left behind
	in, wav := filepath.Join(dir, "in.ogg"), filepath.Join(dir, "in.wav")
	if err := os.WriteFile(in, audio, 0o600); err != nil {
		return "", err
	}
	ffmpeg, _ := w.bin("ffmpeg", w.FFmpeg)
	// whisper reads 16 kHz mono; WhatsApp's voice is Opus, which
	// whisper-cli does not read.
	if _, said, err := run(ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-i", in, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav); err != nil {
		return "", fmt.Errorf("ffmpeg: %v: %s", err, firstLine(said))
	}
	cli, _ := w.bin("whisper-cli", w.Bin)
	words, said, err := run(ctx, cli, "-m", w.ModelPath(), "-l", Language, "-t", fmt.Sprint(Threads), "-nt", "-np", "-f", wav)
	if err != nil {
		return "", fmt.Errorf("whisper-cli: %v: %s", err, firstLine(said))
	}
	return clean(words), nil
}

// run runs a program at the lowest priority there is, so the machine stays
// the owner's while it runs. Its output and what it said on stderr are
// apart: whisper-cli writes the words on stdout and its own lines — the
// backend it loaded, "load_backend: loaded CPU backend from …" — on
// stderr, which a transcription taken from both had in its words.
func run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "nice", append([]string{"-n", "19", name}, args...)...)
	if _, lerr := exec.LookPath("nice"); lerr != nil {
		cmd = exec.CommandContext(ctx, name, args...)
	}
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	err = cmd.Run()
	return out.String(), said.String(), err
}

// clean is whisper's text: its lines joined, the blank ones and its
// "[BLANK_AUDIO]"-like marks left out.
func clean(out string) string {
	var words []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || (strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]")) {
			continue
		}
		words = append(words, line)
	}
	return strings.Join(words, " ")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// ggmlMagic is how a whisper.cpp model file begins ("lmgg", little-endian
// "ggml"): a download that is an error page is not kept as one.
var ggmlMagic = []byte{0x6c, 0x6d, 0x67, 0x67}

// Setup downloads the model to Dir, when it is not there. say is told how
// far it got.
func (w *Whisper) Setup(ctx context.Context, say func(string)) error {
	if _, err := os.Stat(w.ModelPath()); err == nil {
		say("the model is already there: " + w.ModelPath())
		return nil
	}
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ModelURL, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", ModelURL, resp.Status)
	}
	say(fmt.Sprintf("downloading %s (%d MB)…", ModelName, resp.ContentLength>>20))
	tmp, err := os.CreateTemp(w.Dir, ".model-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	head := make([]byte, 4)
	f, err := os.Open(tmp.Name())
	if err != nil {
		return err
	}
	_, _ = io.ReadFull(f, head)
	f.Close()
	if !bytes.Equal(head, ggmlMagic) {
		return errors.New("what was downloaded is not a whisper model")
	}
	if err := os.Rename(tmp.Name(), w.ModelPath()); err != nil {
		return err
	}
	say("the model is in " + w.ModelPath())
	return nil
}
