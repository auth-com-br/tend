package shellpath

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The folders a server started outside a terminal lacks are added after
// its own, none twice. If this regresses, agents installed in a folder
// only the shell rc puts on PATH (asdf's shims, ~/.opencode/bin) are
// reported "not installed" by a server the desktop window started.
func TestTheShellsFoldersAreAddedAfterTheServersOwn(t *testing.T) {
	got := Merge("/usr/bin:/bin", "/home/a/.asdf/shims:/usr/bin:/home/a/.opencode/bin::/bin")
	want := "/usr/bin:/bin:/home/a/.asdf/shims:/home/a/.opencode/bin"
	if got != want {
		t.Fatalf("Merge = %q, want %q", got, want)
	}
}

// What an rc prints before the PATH — a greeting, a version manager's
// notice — is not taken for part of it. If it were, the PATH set would
// hold a folder named after a greeting.
func TestTheShellsPathIsReadPastWhatItsRcPrints(t *testing.T) {
	dir := t.TempDir()
	shell := filepath.Join(dir, "fakesh")
	script := "#!/bin/sh\necho 'welcome back'\nPATH=/from/rc:$PATH\nexport PATH\nshift 3\neval \"$1\"\n"
	if err := os.WriteFile(shell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Login(shell, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if want := "/from/rc:" + os.Getenv("PATH"); got != want {
		t.Fatalf("Login = %q, want %q", got, want)
	}
}

// A shell whose rc never finishes leaves the PATH as it was, within the
// time given. If it regresses, a server waits on a broken rc forever.
func TestAShellThatHangsLeavesThePathAlone(t *testing.T) {
	dir := t.TempDir()
	shell := filepath.Join(dir, "hangsh")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", os.Getenv("PATH"))
	before := os.Getenv("PATH")
	start := time.Now()
	Complete(shell, 300*time.Millisecond)
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Complete took %v", took)
	}
	if os.Getenv("PATH") != before {
		t.Fatalf("PATH changed to %q", os.Getenv("PATH"))
	}
}
