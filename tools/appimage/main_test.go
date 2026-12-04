package main

import (
	"debug/elf"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTheHostKeepsItsCLibraryAndGraphicsAndTheAppImageCarriesQt: what is
// left to the host and what is bundled. If it regresses, an AppImage that
// bundles libc crashes at start on every machine but the builder's, one
// that bundles libGL draws nothing on another GPU's drivers, and one that
// leaves Qt out loads the host's Qt of another version, or none.
func TestTheHostKeepsItsCLibraryAndGraphicsAndTheAppImageCarriesQt(t *testing.T) {
	for _, host := range []string{"libc.so.6", "libm.so.6", "ld-linux-x86-64.so.2", "libstdc++.so.6", "libgcc_s.so.1",
		"libGL.so.1", "libEGL.so.1", "libxcb.so.1", "libX11.so.6", "libwayland-client.so.0", "libfontconfig.so.1", "libz.so.1"} {
		if !excluded(host) {
			t.Errorf("%s would be bundled", host)
		}
	}
	for _, bundled := range []string{"libQt6Core.so.6", "libQt6Quick.so.6", "libicuuc.so.78", "libxkbcommon.so.0",
		"libxcb-cursor.so.0", "libdouble-conversion.so.3", "libmd4c.so.0", "libzstd.so.1"} {
		if excluded(bundled) {
			t.Errorf("%s would be left to the host", bundled)
		}
	}
}

// TestABinaryWithoutTheRpathIsRefused: the AppImage's binary finds its Qt
// through DT_RPATH, which `make appimage` links in. If it regresses, an
// AppImage made from the ordinary build runs with the host's Qt where there
// is one — looking fine on the builder — and fails everywhere else.
func TestABinaryWithoutTheRpathIsRefused(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := hasRpath(self); err == nil {
		t.Fatal("a test binary, linked without the rpath, was taken")
	}
}

// fakeQt lays out a Qt installation as qtpaths describes one — libexec,
// resources, translations, plugins, QML modules — with empty files where
// the real ones would be, and answers qtpaths' queries for it.
func fakeQt(t *testing.T, withWebEngine bool) func(string) (string, error) {
	t.Helper()
	root := t.TempDir()
	files := []string{
		"plugins/platforms/libqxcb.so",
		"qml/QtQml/qmldir", "qml/QtQml/Models/qmldir", "qml/QtQml/WorkerScript/qmldir",
		"qml/QtQuick/qmldir", "qml/QtQuick/Window/qmldir",
		"qml/QtWebChannel/qmldir", "qml/QtPositioning/qmldir",
		"qml/QtQuick/Dialogs/qmldir", "qml/QtQuick/Dialogs/libqtquickdialogsplugin.so",
		"qml/QtQuick/Dialogs/quickimpl/qmldir", "qml/Qt/labs/folderlistmodel/qmldir",
		"qml/QtQuick/Controls/qmldir", "qml/QtQuick/Controls/impl/qmldir",
		"qml/QtQuick/Controls/Basic/qmldir", "qml/QtQuick/Controls/Basic/impl/qmldir",
		"qml/QtQuick/Controls/Fusion/qmldir", "qml/QtQuick/Controls/Fusion/impl/qmldir",
		"qml/QtQuick/Templates/qmldir", "qml/QtQuick/Layouts/qmldir",
	}
	if withWebEngine {
		files = append(files,
			"libexec/QtWebEngineProcess",
			"resources/qtwebengine_resources.pak", "resources/icudtl.dat", "resources/locales/en-US.pak",
			"translations/qtwebengine_locales/en-US.pak",
			"qml/QtWebEngine/qmldir", "qml/QtWebEngine/libqtwebenginequickplugin.so",
			"qml/QtWebEngine/ControlsDelegates/qmldir")
	}
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dirs := map[string]string{
		"QT_INSTALL_LIBS":         filepath.Join(root, "lib"),
		"QT_INSTALL_PLUGINS":      filepath.Join(root, "plugins"),
		"QT_INSTALL_QML":          filepath.Join(root, "qml"),
		"QT_INSTALL_LIBEXECS":     filepath.Join(root, "libexec"),
		"QT_INSTALL_DATA":         root,
		"QT_INSTALL_TRANSLATIONS": filepath.Join(root, "translations"),
	}
	return func(key string) (string, error) {
		if d, ok := dirs[key]; ok {
			return d, nil
		}
		return "", errors.New("no such key: " + key)
	}
}

// TestTheAppImageCarriesTendAndTheBrowser: the AppDir holds tend, and
// QtWebEngine whole — the helper process, its resources and locales, the
// QML modules — with a qt.conf that points Qt at them. If it regresses, the
// AppImage on a machine without tend has no server to start, and its
// browser tab (and the agents' browser_* tools) fails to open, or opens a
// blank page because Chromium found no resources: on the builder, where Qt
// is installed, it would look fine.
func TestTheAppImageCarriesTendAndTheBrowser(t *testing.T) {
	qt, err := qtPaths(fakeQt(t, true))
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	binary, tend := filepath.Join(src, "tend-desktop"), filepath.Join(src, "tend")
	for _, f := range []string{binary, tend} {
		if err := os.WriteFile(f, []byte(filepath.Base(f)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	appDir := filepath.Join(t.TempDir(), "tend-desktop.AppDir")
	elves, err := assemble(appDir, binary, tend, qt)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		"usr/bin/tend-desktop", "usr/bin/tend", "usr/libexec/QtWebEngineProcess",
		"usr/resources/qtwebengine_resources.pak", "usr/resources/icudtl.dat", "usr/resources/locales/en-US.pak",
		"usr/translations/qtwebengine_locales/en-US.pak",
		"usr/qml/QtWebEngine/qmldir", "usr/qml/QtWebChannel/qmldir", "usr/qml/QtPositioning/qmldir",
		"usr/bin/qt.conf", "usr/libexec/qt.conf",
	} {
		if _, err := os.Stat(filepath.Join(appDir, f)); err != nil {
			t.Errorf("the AppDir has no %s: %v", f, err)
		}
	}
	if info, err := os.Stat(filepath.Join(appDir, "usr/bin/tend")); err == nil && info.Mode()&0o111 == 0 {
		t.Errorf("usr/bin/tend is not executable: %v", info.Mode())
	}
	for _, conf := range []string{"usr/bin/qt.conf", "usr/libexec/qt.conf"} {
		b, err := os.ReadFile(filepath.Join(appDir, conf))
		if err != nil {
			continue
		}
		for _, line := range []string{"Prefix=..", "LibraryExecutables=libexec", "Data=.", "Translations=translations", "QmlImports=qml", "Plugins=plugins"} {
			if !strings.Contains(string(b), line+"\n") {
				t.Errorf("%s has no %q:\n%s", conf, line, b)
			}
		}
	}
	// The libraries of the helper process and of the QML plugin are walked
	// for theirs: QtWebEngineCore and what it loads come in that way.
	for _, want := range []string{"usr/libexec/QtWebEngineProcess", "usr/qml/QtWebEngine/libqtwebenginequickplugin.so"} {
		found := false
		for _, e := range elves {
			found = found || e == filepath.Join(appDir, want)
		}
		if !found {
			t.Errorf("%s is not walked for its libraries: %v", want, elves)
		}
	}
}

// TestAQtWithoutTheBrowserIsRefused: an AppImage built against a Qt with
// no QtWebEngine would start, and fail only when someone opens a browser
// tab. If it regresses, such an AppImage gets built — from apt's Qt, or an
// aqt install that left the module out — and published without anyone
// noticing.
func TestAQtWithoutTheBrowserIsRefused(t *testing.T) {
	qt, err := qtPaths(fakeQt(t, false))
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	binary := filepath.Join(src, "tend-desktop")
	if err := os.WriteFile(binary, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = assemble(filepath.Join(t.TempDir(), "AppDir"), binary, binary, qt)
	if err == nil || !strings.Contains(err.Error(), "QtWebEngine") {
		t.Fatalf("a Qt without QtWebEngine was taken: %v", err)
	}
}

// TestLibrariesAreTheBuiltAgainstQtsNotTheHosts: the libraries are looked
// up in Qt's own lib directory before the system's. If it regresses, on a
// builder whose system has a Qt of its own (Ubuntu's 6.2 beside an aqt 6.10)
// the AppImage carries the system's Qt, of another version, and fails at
// start with a missing symbol or library; on one without (CI's Ubuntu 22.04)
// it carries no Qt at all.
func TestLibrariesAreTheBuiltAgainstQtsNotTheHosts(t *testing.T) {
	// ls loads libselinux on Debian and Ubuntu: a copy of it in a directory
	// standing in for Qt's lib/ must be the one taken.
	out, err := exec.Command("ldd", "/bin/ls").Output()
	if err != nil || !strings.Contains(string(out), "libselinux.so.1 => /") {
		t.Skip("no ldd, or an ls without libselinux:", err)
	}
	host := ""
	for _, line := range strings.Split(string(out), "\n") {
		if m := lddLine.FindStringSubmatch(line); m != nil && m[1] == "libselinux.so.1" {
			host = m[2]
		}
	}
	qtLib := t.TempDir()
	if err := copyFile(host, filepath.Join(qtLib, "libselinux.so.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	libs, err := closure([]string{"/bin/ls"}, qtLib)
	if err != nil {
		t.Fatal(err)
	}
	if got := libs["libselinux.so.1"]; got != filepath.Join(qtLib, "libselinux.so.1") {
		t.Fatalf("libselinux.so.1 came from %q, not Qt's lib directory %s", got, qtLib)
	}
}

// TestTheBrowsersHelperFindsEveryLibraryInTheAppImage: QtWebEngineProcess,
// as Qt ships it, has a DT_RUNPATH, which serves only its own libraries;
// what those load in turn (Kerberos, PCRE, libsystemd under the network
// stack) the loader looked for in the host's directories, although the
// AppImage carries them. Its tag becomes DT_RPATH, which serves the whole
// tree, as the window's does. If it regresses, the browser tab's helper
// fails to start on a system without one of those libraries under the same
// name — Fedora's PCRE is not libpcre.so.3 — and every page stays blank.
func TestTheBrowsersHelperFindsEveryLibraryInTheAppImage(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to make an ELF with a RUNPATH")
	}
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "main.c"), filepath.Join(dir, "helper")
	if err := os.WriteFile(src, []byte("int main(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc, "-o", bin, src, "-Wl,-rpath,$ORIGIN/../lib", "-Wl,--enable-new-dtags").CombinedOutput(); err != nil {
		t.Skip("cc cannot link here:", err, string(out))
	}
	if err := hasRpath(bin); err == nil {
		t.Fatal("the stand-in was linked with a DT_RPATH, not a DT_RUNPATH: it proves nothing")
	}
	if err := forceRpath(bin); err != nil {
		t.Fatal(err)
	}
	if err := hasRpath(bin); err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if runpath, _ := f.DynString(elf.DT_RUNPATH); len(runpath) != 0 {
		t.Fatalf("the DT_RUNPATH is still there: %v", runpath)
	}
	if err := exec.Command(bin).Run(); err != nil {
		t.Fatalf("the rewritten program no longer runs: %v", err)
	}
}

// TestALibraryTheBuilderLacksStopsTheBuild: ldd says "not found" for a
// library the builder does not have, and the AppImage cannot carry what is
// not there. If it regresses, the line is skipped and an AppImage missing a
// library is packed and published: on CI's container, where packages are
// installed by a list in ci.yml, one missing from the list goes unnoticed
// until a user's window or browser tab fails to start.
func TestALibraryTheBuilderLacksStopsTheBuild(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to make an ELF with a missing library")
	}
	dir := t.TempDir()
	lib, prog := filepath.Join(dir, "lib"), filepath.Join(dir, "prog")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "x.c")
	if err := os.WriteFile(src, []byte("int tendgone(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc, "-shared", "-fPIC", "-o", filepath.Join(lib, "libtendgone.so"), src).CombinedOutput(); err != nil {
		t.Skip("cc cannot make a shared library here:", err, string(out))
	}
	main := filepath.Join(dir, "main.c")
	if err := os.WriteFile(main, []byte("int tendgone(void);\nint main(void) { return tendgone(); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc, "-o", prog, main, "-L"+lib, "-ltendgone").CombinedOutput(); err != nil {
		t.Skip("cc cannot link here:", err, string(out))
	}
	_, err = closure([]string{prog}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "libtendgone.so") {
		t.Fatalf("a library the builder lacks was skipped: %v", err)
	}
}

// TestTheAppImageCarriesTheDialogsTheWindowAndItsPagesOpen: the QML modules
// loaded only when a dialog opens — found with QML_IMPORT_TRACE=1 on the
// AppDir, opening the folder prompt's chooser and a page's alert() — are in
// the AppDir. They are nested in modules copied without their nested ones
// (QtQuick, QtWebEngine), so each is listed. If it regresses, the window
// starts and looks whole, and then "Choose…" on a folder prompt opens
// nothing, and a page's alert, confirm, file picker or sign-in dialog never
// shows, its page waiting for an answer: only in the AppImage, never where
// the system's Qt has every module.
func TestTheAppImageCarriesTheDialogsTheWindowAndItsPagesOpen(t *testing.T) {
	qt, err := qtPaths(fakeQt(t, true))
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	binary := filepath.Join(src, "tend-desktop")
	if err := os.WriteFile(binary, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(t.TempDir(), "AppDir")
	elves, err := assemble(appDir, binary, binary, qt)
	if err != nil {
		t.Fatal(err)
	}
	for _, module := range []string{
		"QtQuick/Dialogs", "QtQuick/Dialogs/quickimpl", "Qt/labs/folderlistmodel",
		"QtQuick/Controls", "QtQuick/Controls/impl", "QtQuick/Controls/Basic", "QtQuick/Controls/Basic/impl",
		"QtQuick/Controls/Fusion", "QtQuick/Controls/Fusion/impl", "QtQuick/Templates", "QtQuick/Layouts",
		"QtWebEngine/ControlsDelegates",
	} {
		if _, err := os.Stat(filepath.Join(appDir, "usr/qml", module, "qmldir")); err != nil {
			t.Errorf("the AppDir has no QML module %s: %v", module, err)
		}
	}
	plugin := filepath.Join(appDir, "usr/qml/QtQuick/Dialogs/libqtquickdialogsplugin.so")
	if !slices.Contains(elves, plugin) {
		t.Errorf("the dialogs' plugin is not walked for its libraries: %v", elves)
	}
}
