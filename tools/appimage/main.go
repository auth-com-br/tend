// Command appimage makes tend-desktop an AppImage (#75): one file that runs
// on a Linux without Qt installed, because the Qt it was built against is
// inside it.
//
//	go run ./tools/appimage -version v0.18.0 -binary desktop/bin/tend-desktop-appimage -tend bin/tend -out dist
//
// It assembles the AppDir itself — the binary, tend, the Qt libraries the
// window loads, the Qt plugins and QML modules it uses, QtWebEngine for its
// browser tab, the launcher entry and the icon — and hands it to
// appimagetool, the AppImage project's packer, which is the one thing here
// not on an Ubuntu machine and must be downloaded. Without it the AppDir is
// still built and runs as it is (its AppRun), which is how it was checked
// where this was written.
//
// It is built on Ubuntu 22.04 against Qt's own binaries (aqtinstall), in
// CI's appimage job, so that one file runs on any Linux from about 2022 on
// with the browser in it (docs/superpowers/specs/2026-12-03-one-install-
// updates-store-design.md §1). Two things it carries that it once left out:
//
//   - tend, at usr/bin/tend: one download is the whole program. A server
//     must not run from the AppImage's mount, which is gone when the window
//     closes, so the window copies this tend out to its data directory on
//     start and runs that one; the AppDir only carries it.
//   - QtWebEngine — the QML modules (QtWebEngine, QtWebChannel,
//     QtPositioning), the QtWebEngineProcess helper, its resources and
//     locales — so the browser tab and the agents' browser_* tools work on a
//     system without it. It is a Chromium: most of the AppImage's size.
//     qt.conf, beside the window and beside the helper, points Qt at each
//     piece, and the helper's $ORIGIN/../lib becomes a DT_RPATH, as the
//     window's is (forceRpath).
//
// What it does not do, on purpose:
//
//   - It does not set LD_LIBRARY_PATH. The binary is linked with an rpath to
//     its lib/ (`make appimage` does that), because every program the
//     window starts would inherit the variable: the server, and through it
//     the shells and agents in the panes.
//   - It does not bundle glibc, the C++ runtime or the graphics stack (see
//     excluded): those must be the host's. So the AppImage runs on systems
//     with a glibc at least as new as the builder's — build it on the
//     oldest distribution it should run on.
package main

import (
	"debug/elf"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/auth-com-br/tend/internal/launcher"
)

func main() {
	version := flag.String("version", "", "git describe of what was built, for the file's name")
	binary := flag.String("binary", "", "tend-desktop, linked with -rpath '$ORIGIN/../lib' (make appimage)")
	tend := flag.String("tend", "", "the tend to carry, at usr/bin/tend")
	out := flag.String("out", "dist", "where the AppDir and the AppImage go")
	tool := flag.String("appimagetool", "appimagetool", "the appimagetool to pack the AppDir with")
	flag.Parse()
	if err := run(*version, *binary, *tend, *out, *tool); err != nil {
		fmt.Fprintln(os.Stderr, "appimage:", err)
		os.Exit(1)
	}
}

// errNoTool is the AppDir built and nothing to pack it with.
var errNoTool = errors.New("appimagetool not found")

func run(version, binary, tend, out, tool string) error {
	if version == "" || binary == "" || tend == "" {
		return errors.New("usage: appimage -version v0.18.0 -binary tend-desktop -tend tend [-out dist]")
	}
	if err := hasRpath(binary); err != nil {
		return err
	}
	qt, err := qtPaths(queryQt)
	if err != nil {
		return err
	}
	appDir := filepath.Join(out, "tend-desktop.AppDir")
	if err := os.RemoveAll(appDir); err != nil {
		return err
	}
	elves, err := assemble(appDir, binary, tend, qt)
	if err != nil {
		return err
	}
	helper := filepath.Join(appDir, "usr", "libexec", "QtWebEngineProcess")
	if err := forceRpath(helper); err != nil {
		return err
	}
	if err := hasRpath(helper); err != nil {
		return fmt.Errorf("%w: QtWebEngineProcess from Qt's own binaries (aqtinstall) is linked so; this Qt's is not", err)
	}
	libs, err := closure(elves, qt.libs)
	if err != nil {
		return err
	}
	usr := filepath.Join(appDir, "usr")
	for name, from := range libs {
		if err := copyFile(from, filepath.Join(usr, "lib", name), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(appDir, "tend-desktop.desktop"), []byte(launcher.WindowEntry("tend-desktop", "")), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(appDir, "tend.svg"), launcher.Icon(), 0o644); err != nil {
		return err
	}
	if err := os.Symlink("tend.svg", filepath.Join(appDir, ".DirIcon")); err != nil {
		return err
	}
	// AppRun is the binary itself: a link, so /proc/self/exe — and with it
	// Qt's application directory, where qt.conf is — is usr/bin.
	if err := os.Symlink("usr/bin/tend-desktop", filepath.Join(appDir, "AppRun")); err != nil {
		return err
	}
	fmt.Printf("%s: tend-desktop, tend, %d libraries, %d plugins and QML files\n", appDir, len(libs), len(elves)-2)

	path, err := exec.LookPath(tool)
	if err != nil {
		return fmt.Errorf("%w (%s): the AppDir above runs as it is (%s/AppRun); get appimagetool from the AppImage project and run make appimage APPIMAGETOOL=/path/to/it", errNoTool, tool, appDir)
	}
	arch := appImageArch(runtime.GOARCH)
	image := filepath.Join(out, fmt.Sprintf("tend-desktop-%s-%s.AppImage", strings.TrimPrefix(version, "v"), arch))
	cmd := exec.Command(path, appDir, image)
	cmd.Env = append(os.Environ(), "ARCH="+arch)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("appimagetool: %w", err)
	}
	fmt.Println(image)
	return nil
}

// qtConf is written beside the window and beside QtWebEngineProcess, both
// one level under usr/, which is the Prefix each resolves the rest against.
// qt.conf in a program's directory is where Qt looks before its compiled-in
// paths, which for apt's Qt are the host's /usr/lib — another Qt's, of
// another version, or none. QtWebEngine reads LibraryExecutables for its
// helper, Data for resources/ (Chromium's .pak files, ICU's data, V8's
// snapshot) and Translations for qtwebengine_locales/; without the last two
// a page renders blank or the helper exits at start.
const qtConf = "[Paths]\nPrefix=..\nLibraries=lib\nLibraryExecutables=libexec\nPlugins=plugins\nQmlImports=qml\nQml2Imports=qml\nData=.\nTranslations=translations\n"

// assemble puts the window, tend and the Qt the window runs on into appDir's
// usr/, and says which of the files are ELF objects whose libraries must
// come along. The libraries themselves, the launcher entry and AppRun are
// run's.
func assemble(appDir, binary, tend string, qt qtDirs) ([]string, error) {
	usr := filepath.Join(appDir, "usr")
	// QtWebEngine first: a Qt without it is refused before anything is
	// copied, rather than making an AppImage whose browser tab fails only
	// when someone opens one.
	helper := filepath.Join(qt.libexecs, "QtWebEngineProcess")
	if _, err := os.Stat(helper); err != nil {
		return nil, fmt.Errorf("this Qt has no QtWebEngine (%v): install it with aqt install-qt ... -m qtwebengine qtwebchannel qtpositioning", err)
	}
	if err := copyFile(binary, filepath.Join(usr, "bin", "tend-desktop"), 0o755); err != nil {
		return nil, err
	}
	// tend is a static Go binary: it is copied, never walked for libraries.
	if err := copyFile(tend, filepath.Join(usr, "bin", "tend"), 0o755); err != nil {
		return nil, err
	}
	elves := []string{filepath.Join(usr, "bin", "tend-desktop")}
	dst := filepath.Join(usr, "libexec", "QtWebEngineProcess")
	if err := copyFile(helper, dst, 0o755); err != nil {
		return nil, err
	}
	elves = append(elves, dst)
	if err := copyTree(filepath.Join(qt.data, "resources"), filepath.Join(usr, "resources")); err != nil {
		return nil, err
	}
	if err := copyTree(filepath.Join(qt.translations, "qtwebengine_locales"), filepath.Join(usr, "translations", "qtwebengine_locales")); err != nil {
		return nil, err
	}
	for _, p := range plugins {
		matches, _ := filepath.Glob(filepath.Join(qt.plugins, p))
		for _, m := range matches {
			dst := filepath.Join(usr, "plugins", strings.TrimPrefix(m, qt.plugins+"/"))
			if err := copyFile(m, dst, 0o755); err != nil {
				return nil, err
			}
			elves = append(elves, dst)
		}
	}
	for _, module := range slices.Concat(qmlModules, webModules, dialogModules) {
		got, err := copyModule(filepath.Join(qt.qml, module), filepath.Join(usr, "qml", module))
		if err != nil {
			return nil, err
		}
		elves = append(elves, got...)
	}
	for _, dir := range []string{"bin", "libexec"} {
		if err := os.WriteFile(filepath.Join(usr, dir, "qt.conf"), []byte(qtConf), 0o644); err != nil {
			return nil, err
		}
	}
	return elves, nil
}

// plugins are the Qt plugins the window can use, as globs under Qt's
// plugin directory: the X11, Wayland and offscreen platforms and what each
// needs to draw, input methods (a compose key, ibus), and the image formats
// and icon engines Qt Quick reads. A missing one is skipped: not every Qt
// build has Wayland.
var plugins = []string{
	"platforms/libqxcb.so",
	"platforms/libqwayland*.so",
	"platforms/libqoffscreen.so",
	"xcbglintegrations/*.so",
	"wayland-shell-integration/*.so",
	"wayland-graphics-integration-client/*.so",
	"wayland-decoration-client/*.so",
	"platforminputcontexts/*.so",
	"imageformats/*.so",
	"iconengines/*.so",
}

// qmlModules are the QML modules tend-desktop loads (the same list as
// tools/deb's desktopQML, by directory). Each is copied without the modules
// nested in its directory — QtQuick's holds Controls and the rest, which
// the window does not import — so those it does use are listed on their own.
var qmlModules = []string{"QtQml", "QtQml/Models", "QtQml/WorkerScript", "QtQuick", "QtQuick/Window"}

// webModules are the QML modules of the browser tab: QtWebEngine, which the
// window imports, and the two its qmldir depends on.
var webModules = []string{"QtWebEngine", "QtWebChannel", "QtPositioning"}

// dialogModules are what is loaded only when a dialog opens, so a window
// that merely starts never shows them missing. Found with
// QML_IMPORT_TRACE=1 on the AppDir against Qt 6.8.3, opening a folder
// prompt's "Choose…" (FolderPick.qml: QtQuick.Dialogs, whose non-native
// FolderDialog is drawn with Controls in the Basic style and lists folders
// with folderlistmodel) and a page's alert() (QtWebEngine.ControlsDelegates,
// the default UI of alerts, confirms, file pickers and sign-ins, which
// QtWebEngine draws with Controls in the Fusion style). Each module's .qml
// files are compiled into its plugin (its qmldir's "prefer :/…"), so the
// flat copy copyModule makes is whole. A style other than these two, asked
// for with QT_QUICK_CONTROLS_STYLE, is not carried.
var dialogModules = []string{
	"QtQuick/Dialogs", "QtQuick/Dialogs/quickimpl", "Qt/labs/folderlistmodel",
	"QtQuick/Controls", "QtQuick/Controls/impl",
	"QtQuick/Controls/Basic", "QtQuick/Controls/Basic/impl",
	"QtQuick/Controls/Fusion", "QtQuick/Controls/Fusion/impl",
	"QtQuick/Templates", "QtQuick/Layouts",
	"QtWebEngine/ControlsDelegates",
}

// qtDirs are the directories of the Qt the window was built against, as
// qtpaths names them.
type qtDirs struct{ libs, plugins, qml, libexecs, data, translations string }

// qtPaths asks Qt where its pieces are, as Qt's own deployment tools do,
// through query: queryQt, or a stand-in in the tests.
func qtPaths(query func(key string) (string, error)) (qtDirs, error) {
	var d qtDirs
	for _, q := range []struct {
		key string
		dst *string
	}{
		{"QT_INSTALL_LIBS", &d.libs},
		{"QT_INSTALL_PLUGINS", &d.plugins},
		{"QT_INSTALL_QML", &d.qml},
		{"QT_INSTALL_LIBEXECS", &d.libexecs},
		{"QT_INSTALL_DATA", &d.data},
		{"QT_INSTALL_TRANSLATIONS", &d.translations},
	} {
		v, err := query(q.key)
		if err != nil {
			return d, err
		}
		*q.dst = v
	}
	return d, nil
}

// queryQt asks the Qt on PATH for one of its directories.
func queryQt(key string) (string, error) {
	for _, tool := range []string{"qtpaths6", "qtpaths", "qmake6"} {
		if out, err := exec.Command(tool, "-query", key).Output(); err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", errors.New("neither qtpaths6 nor qmake6 answers: is Qt 6 on PATH?")
}

// hasRpath refuses a binary that would load the host's Qt instead of its
// own: one not linked by `make appimage`.
func hasRpath(binary string) error {
	f, err := elf.Open(binary)
	if err != nil {
		return err
	}
	defer f.Close()
	paths, _ := f.DynString(elf.DT_RPATH)
	for _, p := range paths {
		if strings.Contains(p, "$ORIGIN/../lib") {
			return nil
		}
	}
	return fmt.Errorf("%s has no DT_RPATH $ORIGIN/../lib: build it with make appimage, which links it so", binary)
}

// forceRpath turns an ELF file's DT_RUNPATH into a DT_RPATH, in place: the
// same string, another tag, as patchelf --force-rpath does when the string
// stays. QtWebEngineProcess comes with a RUNPATH of $ORIGIN/../lib, which
// the loader uses for the program's own libraries only; a DT_RPATH serves
// the libraries those load too, so the whole tree resolves in the
// AppImage's usr/lib and none of it on the host (see hasRpath). A file with
// no RUNPATH is left as it is.
func forceRpath(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	var off, size uint64
	for _, p := range f.Progs {
		if p.Type == elf.PT_DYNAMIC {
			off, size = p.Off, p.Filesz
		}
	}
	class, order := f.Class, f.ByteOrder
	f.Close()
	if size == 0 {
		return fmt.Errorf("%s has no dynamic section", path)
	}
	entry := uint64(16)
	if class == elf.ELFCLASS32 {
		entry = 8
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	dyn := make([]byte, size)
	if _, err := file.ReadAt(dyn, int64(off)); err != nil {
		file.Close()
		return err
	}
	for i := uint64(0); i+entry <= size; i += entry {
		var t uint64
		if entry == 16 {
			t = order.Uint64(dyn[i:])
		} else {
			t = uint64(order.Uint32(dyn[i:]))
		}
		if elf.DynTag(t) == elf.DT_NULL {
			break
		}
		if elf.DynTag(t) != elf.DT_RUNPATH {
			continue
		}
		tag := make([]byte, entry/2)
		if entry == 16 {
			order.PutUint64(tag, uint64(elf.DT_RPATH))
		} else {
			order.PutUint32(tag, uint32(elf.DT_RPATH))
		}
		if _, err := file.WriteAt(tag, int64(off+i)); err != nil {
			file.Close()
			return err
		}
	}
	return file.Close()
}

// copyModule copies one QML module's files, not the modules nested in it,
// and says which of them are libraries.
func copyModule(from, to string) ([]string, error) {
	entries, err := os.ReadDir(from)
	if err != nil {
		return nil, fmt.Errorf("QML module %s: %w", from, err)
	}
	var elves []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(to, e.Name())
		if err := copyFile(filepath.Join(from, e.Name()), dst, 0o644); err != nil {
			return nil, err
		}
		if strings.HasSuffix(e.Name(), ".so") {
			if err := os.Chmod(dst, 0o755); err != nil {
				return nil, err
			}
			elves = append(elves, dst)
		}
	}
	return elves, nil
}

// copyTree copies a directory's files and the directories under it, as
// they are: QtWebEngine's resources and locales, which are data, not
// libraries.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		return copyFile(p, filepath.Join(to, rel), 0o644)
	})
}

// lddLine is one of ldd's "libfoo.so.1 => /usr/lib/…/libfoo.so.1 (0x…)".
var lddLine = regexp.MustCompile(`^\s*(\S+) => (/\S+) \(0x[0-9a-f]+\)$`)

// lddMissing is ldd's "libfoo.so.1 => not found".
var lddMissing = regexp.MustCompile(`^\s*(\S+) => not found$`)

// closure is every library the ELF files load, by the name they ask for it
// by, less those that must be the host's. ldd answers with the whole tree,
// so one call per file is the closure.
//
// ldd is asked with Qt's own lib directory first on LD_LIBRARY_PATH — here,
// at build time, never in the AppImage. The copies being walked look for
// their libraries in the AppDir's usr/lib, empty until this returns, so
// without it ldd finds Qt where the system keeps one: on a builder with
// Ubuntu's Qt 6.2 beside aqt's Qt it took 6.2's libraries for a window
// built against the other (and found no libQt6QmlMeta), and on CI's Ubuntu
// 22.04, with no system Qt, it would find none to bundle.
func closure(elves []string, qtLibs string) (map[string]string, error) {
	libs := map[string]string{}
	for _, e := range elves {
		cmd := exec.Command("ldd", e)
		cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+qtLibs)
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("ldd %s: %w", e, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			// A library the builder does not have cannot be carried: the
			// AppImage would be packed without it and fail on the machines
			// it is for. One left to the host may be missing here; the
			// host brings its own.
			if m := lddMissing.FindStringSubmatch(line); m != nil && !excluded(m[1]) {
				return nil, fmt.Errorf("%s needs %s, which this machine does not have: install it, the AppImage carries it", e, m[1])
			}
			m := lddLine.FindStringSubmatch(line)
			if m == nil || excluded(m[1]) {
				continue
			}
			libs[m[1]] = m[2]
		}
	}
	return libs, nil
}

// hostLibs are the libraries an AppImage leaves to the host, from the
// AppImage project's excludelist: the C library and its parts, which must
// match the dynamic loader; the C++ runtime, which the graphics drivers
// load too; and the graphics stack, which is the host's drivers'. Bundling
// any of them breaks the AppImage on the machines it is for.
var hostLibs = regexp.MustCompile(`^(ld-linux.*|lib(c|m|dl|rt|pthread|resolv|util|anl|nsl|mvec|thread_db|BrokenLocale|nss_.*)\.so\..*` +
	`|lib(stdc\+\+|gcc_s)\.so\..*` +
	`|lib(GL|EGL|GLX|GLdispatch|OpenGL|GLESv2|drm|gbm)\.so\..*` +
	`|lib(X11|X11-xcb|xcb|xcb-dri2|xcb-dri3|xcb-present|xcb-sync|xshmfence)\.so\..*` +
	`|lib(wayland-client|wayland-server|wayland-egl|wayland-cursor)\.so\..*` +
	`|lib(fontconfig|freetype|harfbuzz|expat|z|asound|gpg-error|com_err)\.so\..*)$`)

func excluded(soname string) bool { return hostLibs.MatchString(soname) }

// appImageArch is Go's architecture as AppImage file names spell it.
func appImageArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return goarch
}

// copyFile copies the bytes behind a path — a library's link is followed —
// to dst, creating its directory.
func copyFile(from, to string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
