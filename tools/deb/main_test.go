package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGitDescribeBecomesADebianVersionThatSortsAsTheBuildsDo: a release, a
// build after it, a pre-release, a dirty tree and a tree with no tag. If it
// regresses, dpkg refuses the package's version, or apt takes a build from
// before a release for an upgrade over it.
func TestGitDescribeBecomesADebianVersionThatSortsAsTheBuildsDo(t *testing.T) {
	for describe, want := range map[string]string{
		"v0.18.0":                   "0.18.0",
		"v0.18.0-17-gfb2cbbb":       "0.18.0+git17.gfb2cbbb",
		"v0.18.0-17-gfb2cbbb-dirty": "0.18.0+git17.gfb2cbbb+dirty",
		"v0.19.0-rc1":               "0.19.0~rc1",
		"v0.19.0-rc1-2-gabc1234":    "0.19.0~rc1+git2.gabc1234",
		"fb2cbbb":                   "0~gfb2cbbb",
		"fb2cbbb-dirty":             "0~gfb2cbbb+dirty",
	} {
		got, err := DebVersion(describe)
		if err != nil || got != want {
			t.Errorf("%s: got %q %v, want %q", describe, got, err, want)
		}
	}
	for _, bad := range []string{"", "unknown", "v0.18.0 rm"} {
		if v, err := DebVersion(bad); err == nil {
			t.Errorf("%q was taken, as %q", bad, v)
		}
	}
	// dpkg's own ordering, where dpkg is here: the order the builds were
	// made in is the order apt upgrades in.
	if _, err := exec.LookPath("dpkg"); err == nil {
		order := []string{"0~gfb2cbbb", "0.19.0~rc1", "0.19.0~rc1+git2.gabc1234", "0.19.0", "0.19.0+git1.gabc"}
		for i := 1; i < len(order); i++ {
			if err := exec.Command("dpkg", "--compare-versions", order[i-1], "lt", order[i]).Run(); err != nil {
				t.Errorf("dpkg does not sort %s before %s", order[i-1], order[i])
			}
		}
	}
}

// TestThePackagesCarryTheirFilesAndDependOnTheRightThings: the control file
// of each package and, where dpkg-deb is installed, the .deb it builds. If
// it regresses, tend-desktop installs without the QML modules it cannot
// start without, or with a tend of another version than its own, or the
// launcher entry is missing.
func TestThePackagesCarryTheirFilesAndDependOnTheRightThings(t *testing.T) {
	if _, err := exec.LookPath("dpkg-deb"); err != nil {
		t.Skip("dpkg-deb is not installed")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tend", "tend-desktop"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root, _ := filepath.Abs("../..")
	b := builder{arch: "amd64", out: filepath.Join(dir, "out"), root: root, maintainer: "Ana <ana@example.com>",
		shlibdeps: func(string) (string, error) { return "libqt6quick6 (>= 6.6.0), libc6 (>= 2.34)", nil }}
	if err := b.run("v0.18.0-3-gabc1234", filepath.Join(bin, "tend"), filepath.Join(bin, "tend-desktop")); err != nil {
		t.Fatal(err)
	}
	inspect := func(deb string, args ...string) string {
		out, err := exec.Command("dpkg-deb", append(args, filepath.Join(b.out, deb))...).CombinedOutput()
		if err != nil {
			t.Fatalf("dpkg-deb %v %s: %v\n%s", args, deb, err, out)
		}
		return string(out)
	}
	desktop := inspect("tend-desktop_0.18.0+git3.gabc1234_amd64.deb", "-f")
	for _, want := range []string{
		"Depends: libc6 (>= 2.34), libqt6quick6 (>= 6.6.0), qml6-module-qtqml,",
		"qml6-module-qtquick-dialogs", "qml6-module-qtquick-window",
		"Recommends: qml6-module-qtwebengine, qt6-wayland, qt6-gtk-platformtheme",
	} {
		if !strings.Contains(desktop, want) {
			t.Errorf("tend-desktop's control lacks %q:\n%s", want, desktop)
		}
	}
	files := inspect("tend-desktop_0.18.0+git3.gabc1234_amd64.deb", "-c")
	for _, want := range []string{"-rwxr-xr-x root/root", "./usr/bin/tend-desktop", "./usr/share/applications/tend-desktop.desktop", "./usr/share/doc/tend-desktop/copyright"} {
		if !strings.Contains(files, want) {
			t.Errorf("tend-desktop's files lack %q:\n%s", want, files)
		}
	}
	files = inspect("tend_0.18.0+git3.gabc1234_amd64.deb", "-c")
	for _, want := range []string{"./usr/bin/tend", "./usr/share/applications/tend.desktop", "./usr/share/icons/hicolor/scalable/apps/tend.svg"} {
		if !strings.Contains(files, want) {
			t.Errorf("tend's files lack %q:\n%s", want, files)
		}
	}
	if control := inspect("tend_0.18.0+git3.gabc1234_amd64.deb", "-f"); strings.Contains(control, "Depends:") {
		t.Errorf("tend is static and depends on nothing:\n%s", control)
	}
	if _, err := os.Stat(filepath.Join(b.out, "tend-whatsapp_0.18.0+git3.gabc1234_amd64.deb")); err == nil {
		t.Error("WhatsApp is no package: it comes from the plugin store")
	}
}

// TestTheWindowsPackageIsTheWholeOfTend: tend-desktop carries /usr/bin/tend
// beside its own binary, provides tend at its version and replaces the
// packages that held it. If it regresses, installing the window leaves a
// second tend to update by hand, or apt refuses it over an installed
// tend-whatsapp that still depends on the old tend.
func TestTheWindowsPackageIsTheWholeOfTend(t *testing.T) {
	if _, err := exec.LookPath("dpkg-deb"); err != nil {
		t.Skip("dpkg-deb is not installed")
	}
	dir := t.TempDir()
	for _, name := range []string{"tend", "tend-desktop"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root, _ := filepath.Abs("../..")
	b := builder{arch: "amd64", out: filepath.Join(dir, "out"), root: root, maintainer: "Ana <ana@example.com>",
		shlibdeps: func(string) (string, error) { return "libc6 (>= 2.34)", nil }}
	if err := b.run("v0.23.0", filepath.Join(dir, "tend"), filepath.Join(dir, "tend-desktop")); err != nil {
		t.Fatal(err)
	}
	deb := filepath.Join(b.out, "tend-desktop_0.23.0_amd64.deb")
	control, err := exec.Command("dpkg-deb", "-f", deb).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, control)
	}
	for _, want := range []string{"Provides: tend (= 0.23.0)\n", "Conflicts: tend, tend-whatsapp\n", "Replaces: tend, tend-whatsapp\n"} {
		if !strings.Contains(string(control), want) {
			t.Errorf("control lacks %q:\n%s", want, control)
		}
	}
	if strings.Contains(string(control), "Depends: tend (") {
		t.Errorf("the window must not depend on a separate tend:\n%s", control)
	}
	files, err := exec.Command("dpkg-deb", "-c", deb).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, files)
	}
	for _, want := range []string{"./usr/bin/tend\n", "./usr/bin/tend-desktop\n"} {
		if !strings.Contains(string(files), want) {
			t.Errorf("files lack %q:\n%s", want, files)
		}
	}
	if err := (builder{arch: "amd64", out: b.out, root: root, shlibdeps: b.shlibdeps}).run("v0.23.0", "", filepath.Join(dir, "tend-desktop")); err == nil || !strings.Contains(err.Error(), "-tend is required") {
		t.Errorf("a window without tend was packaged: %v", err)
	}
}
