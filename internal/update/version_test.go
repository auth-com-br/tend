package update

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestVersionsAreHerdrsThreeNumbers: a release's version is major.minor.patch
// with an optional v, compared number by number; a development build's is
// not a version. If it regresses, 0.10.0 sorts before 0.9.0, or a build made
// from a working tree is told to "update" back to the release it came from.
func TestVersionsAreHerdrsThreeNumbers(t *testing.T) {
	for _, s := range []string{"v0.3.0", "0.3.0", " v1.2.3 "} {
		if _, ok := ParseVersion(s); !ok {
			t.Errorf("%q is a version", s)
		}
	}
	for _, s := range []string{"development build", "v0.3.0-3-g8e35891-dirty", "0.3", "v0.3.0.1", "v0.x.0", "v0.3.+1"} {
		if _, ok := ParseVersion(s); ok {
			t.Errorf("%q is not a version", s)
		}
	}
	cases := []struct {
		release, running string
		newer            bool
	}{
		{"v0.4.0", "v0.3.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.3.1", "v0.3.0", true},
		{"v0.3.0", "v0.3.0", false},
		{"v0.2.9", "v0.3.0", false},
		{"v0.4.0", "v0.3.0-3-g8e35891-dirty", false},
		{"v0.4.0", "development build", false},
		{"nonsense", "v0.3.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.release, c.running); got != c.newer {
			t.Errorf("Newer(%q, %q) = %v", c.release, c.running, got)
		}
	}
}

// TestAManifestIsMadeFromARelease: `make dist`'s checksums become a manifest
// in the shape Fetch reads, each binary under the platform name ReleaseFor
// looks up, and a release without notes is refused. If it regresses, the
// published manifest names no binary for anyone, and every check fails.
func TestAManifestIsMadeFromARelease(t *testing.T) {
	sums := "aaa  tend-linux-amd64\nbbb  tend-darwin-arm64\nccc  SHA256SUMS\n"
	raw, err := NewManifest("v0.4.0", "### New\n- things\n", "https://example.test/download/v0.4.0/", sums)
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != "v0.4.0" || m.Notes != "### New\n- things" {
		t.Errorf("version and notes: %+v", m)
	}
	if m.Assets["linux-x86_64"] != "https://example.test/download/v0.4.0/tend-linux-amd64" || m.SHA256["linux-x86_64"] != "aaa" {
		t.Errorf("linux: %+v", m)
	}
	if m.Assets["darwin-aarch64"] == "" || m.SHA256["darwin-aarch64"] != "bbb" || len(m.Assets) != 2 {
		t.Errorf("darwin, and nothing that is not a binary: %+v", m)
	}
	if _, err := NewManifest("v0.4.0", "  ", "https://x", sums); err == nil {
		t.Error("a release without notes is refused")
	}
}

const releaseSums = `a1  tend-linux-amd64
a2  tend-whatsapp-linux-amd64
a3  tend-whatsapp-darwin-arm64
a4  tend-desktop_0.23.0_amd64.deb
a5  tend-desktop-0.23.0-x86_64.AppImage
a6  tend_0.23.0_amd64.deb
a7  SHA256SUMS
`

func manifestOf(t *testing.T, sums string) Manifest {
	t.Helper()
	raw, err := NewManifest("v0.23.0", "notes", "https://example.test/v0.23.0", sums)
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestTheManifestPutsEachFileOfTheReleaseInItsPlace: tend's binary is the
// manifest's Assets, the window's packages are Desktop, and a plugin's
// binaries are its catalog entry; the tend package for apt is nowhere. If it
// regresses, `tend update` installs a plugin's binary as tend itself, or the
// window's updater offers the wrong package.
func TestTheManifestPutsEachFileOfTheReleaseInItsPlace(t *testing.T) {
	m := manifestOf(t, releaseSums)
	if len(m.Assets) != 1 || m.Assets["linux-x86_64"] != "https://example.test/v0.23.0/tend-linux-amd64" {
		t.Errorf("Assets is only tend's binary: %+v", m.Assets)
	}
	if m.Desktop == nil {
		t.Fatal("no desktop")
	}
	if d := m.Desktop.Deb["linux-x86_64"]; !strings.HasSuffix(d.URL, "tend-desktop_0.23.0_amd64.deb") || d.SHA256 != "a4" {
		t.Errorf("deb: %+v", d)
	}
	if d := m.Desktop.AppImage["linux-x86_64"]; !strings.HasSuffix(d.URL, "tend-desktop-0.23.0-x86_64.AppImage") || d.SHA256 != "a5" {
		t.Errorf("appimage: %+v", d)
	}
	if len(m.Plugins) != 1 || m.Plugins[0].ID != "whatsapp" {
		t.Fatalf("plugins: %+v", m.Plugins)
	}
	p := m.Plugins[0]
	want := KnownPlugins["whatsapp"]
	if p.Name != want.Name || p.Warning != want.Warning || p.MCP.Name != "whatsapp" || p.Binary != "tend-whatsapp" {
		t.Errorf("plugin metadata: %+v", p)
	}
	if p.Assets["linux-x86_64"].SHA256 != "a2" || p.Assets["darwin-aarch64"].SHA256 != "a3" || len(p.Assets) != 2 {
		t.Errorf("plugin assets: %+v", p.Assets)
	}
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "tend_0.23.0_amd64.deb") {
		t.Error("the apt package of tend is in the manifest")
	}
}

// TestAFileOfAnUnknownPluginIsNotListed: only plugins the catalog knows are
// offered. If it regresses, any file named tend-<word>-… in a release becomes
// a store entry with no description or warning.
func TestAFileOfAnUnknownPluginIsNotListed(t *testing.T) {
	m := manifestOf(t, "a1  tend-linux-amd64\nb1  tend-foo-linux-amd64\n")
	if len(m.Plugins) != 0 || len(m.Assets) != 1 {
		t.Errorf("foo leaked: %+v", m)
	}
}

// TestAnOlderTendStillReadsTheManifest: a tend that knows only Version,
// Notes, Assets and SHA256 reads the new manifest and finds its own binary.
// If it regresses, installed copies cannot update to the release that
// introduced the store.
func TestAnOlderTendStillReadsTheManifest(t *testing.T) {
	raw, err := NewManifest("v0.23.0", "notes", "https://example.test/v0.23.0", releaseSums)
	if err != nil {
		t.Fatal(err)
	}
	var old struct {
		Version, Notes string
		Assets         map[string]string
		SHA256         map[string]string
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if old.Assets["linux-x86_64"] != "https://example.test/v0.23.0/tend-linux-amd64" || old.SHA256["linux-x86_64"] != "a1" || len(old.Assets) != 1 {
		t.Errorf("old reader: %+v", old)
	}
}
