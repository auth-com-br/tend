package explorer

import (
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// TestRevealAsksTheFileManagerToSelectTheFile: "Show in folder" asks the
// desktop's file manager, over the freedesktop D-Bus call, to open the
// file's folder with the file selected, and opens the folder alone where no
// file manager answers it. If it regresses, the window's link menu opens
// nothing, or a folder the person must then search for the file in.
func TestRevealAsksTheFileManagerToSelectTheFile(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("a Mac's is open -R")
	}
	var ran [][]string
	var opened []string
	fail := false
	run, fallback := revealRun, revealFallback
	t.Cleanup(func() { revealRun, revealFallback = run, fallback })
	revealRun = func(name string, args ...string) error {
		ran = append(ran, append([]string{name}, args...))
		if fail {
			return errors.New("no file manager on the bus")
		}
		return nil
	}
	revealFallback = func(path string) error { opened = append(opened, path); return nil }

	path := "/tmp/a dir/it's #1.go"
	if err := RevealInFileManager(path); err != nil {
		t.Fatal(err)
	}
	want := []string{"gdbus", "call", "--session",
		"--dest", "org.freedesktop.FileManager1",
		"--object-path", "/org/freedesktop/FileManager1",
		"--method", "org.freedesktop.FileManager1.ShowItems",
		"['file:///tmp/a%20dir/it%27s%20%231.go']", ""}
	if len(ran) != 1 || !reflect.DeepEqual(ran[0], want) {
		t.Fatalf("ran %q, want %q", ran, want)
	}
	if len(opened) != 0 {
		t.Errorf("opened %q as well", opened)
	}

	fail = true
	if err := RevealInFileManager(path); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != filepath.Dir(path) {
		t.Errorf("with no file manager answering, opened %q; want the folder", opened)
	}
}
