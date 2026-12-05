package explorer

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// RevealInFileManager shows a file in its folder, selected, in the
// desktop's file manager: the freedesktop FileManager1.ShowItems call over
// D-Bus, which Nautilus, Dolphin, Nemo and Thunar answer, or open -R on a
// Mac. Where nothing answers the call, the folder is opened as
// openWithSystem opens anything, without the selection.
func RevealInFileManager(path string) error {
	if runtime.GOOS == "darwin" {
		return revealRun("open", "-R", path)
	}
	// The argument is a GVariant array of strings, written in its text
	// form: url.URL escapes a quote in the path (%27), which would
	// otherwise end the string.
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	items := "['" + uri + "']"
	err := revealRun("gdbus", "call", "--session",
		"--dest", "org.freedesktop.FileManager1",
		"--object-path", "/org/freedesktop/FileManager1",
		"--method", "org.freedesktop.FileManager1.ShowItems",
		items, "")
	if err == nil {
		return nil
	}
	return revealFallback(filepath.Dir(path))
}

// revealRun runs the call and waits for its answer, which a file manager
// gives at once: its failure is what sends RevealInFileManager to the
// fallback. Tests replace it.
var revealRun = func(name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

// revealFallback opens a folder without selecting anything in it.
var revealFallback = openWithSystem
