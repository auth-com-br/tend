package update

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// StableManifest is where the stable channel's manifest is published: an
// asset of the latest GitHub release, which GitHub serves at a fixed URL
// that follows each new release. herdr publishes its manifest on its own
// site; tend has its releases on GitHub and nowhere else, and this needs
// nothing more to keep true.
const StableManifest = "https://github.com/auth-com-br/tend/releases/latest/download/latest.json"

// Version is a release's version, herdr's `Version`: major.minor.patch,
// with an optional leading v, and nothing else.
type Version struct{ Major, Minor, Patch int }

// ParseVersion reads a release's version. A development build's
// ("v0.3.0-3-g8e35891-dirty", "development build") is not one, and is
// refused: two of those have no order, and herdr's background check does
// not run from a build that is not a release either.
func ParseVersion(s string) (Version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, false
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || p == "" || p[0] == '+' {
			return Version{}, false
		}
		n[i] = v
	}
	return Version{n[0], n[1], n[2]}, true
}

// Less orders two versions, part by part.
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Newer reports whether a release is newer than the build running, as
// herdr's stable channel decides whether to offer one. Both must be release
// versions; anything else is not newer, so a development build is never
// told to "update" to the release it was built past.
func Newer(release, running string) bool {
	r, ok := ParseVersion(release)
	if !ok {
		return false
	}
	c, ok := ParseVersion(running)
	return ok && c.Less(r)
}

// Release file names, matched strictly so that a file which merely starts
// with "tend-" (a plugin's binary, the window's package, tend's own apt
// package) is never taken for tend's binary: `tend update` would install it.
var (
	tendBinaryName = regexp.MustCompile(`^tend-(linux|darwin)-(amd64|arm64)$`)
	pluginName     = regexp.MustCompile(`^tend-([a-z]+)-(linux|darwin)-(amd64|arm64)$`)
	desktopDebName = regexp.MustCompile(`^tend-desktop_[^_]+_(amd64|arm64)\.deb$`)
	desktopAppName = regexp.MustCompile(`^tend-desktop-[^-]+-(x86_64|aarch64)\.AppImage$`)
)

// platformKey names a platform as the manifest does: "linux-x86_64".
func platformKey(os, arch string) string {
	switch arch {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	}
	return os + "-" + arch
}

// NewManifest is the manifest for a release whose files are published at
// base (a URL ending in the release's directory), named as `make dist` and
// the packaging tools name them, with their checksums from sums, in
// SHA256SUMS form ("<hex>  <name>" per line): tend's binary
// "tend-<os>-<arch>", the plugins' "tend-<id>-<os>-<arch>" (only those in
// KnownPlugins) and the window's .deb and AppImage.
func NewManifest(version, notes, base, sums string) ([]byte, error) {
	m := Manifest{Version: version, Notes: strings.TrimSpace(notes), Assets: map[string]string{}, SHA256: map[string]string{}}
	base = strings.TrimSuffix(base, "/")
	plugins := map[string]*Plugin{}
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		sum, name := fields[0], fields[1]
		asset := Asset{URL: base + "/" + name, SHA256: sum}
		if g := tendBinaryName.FindStringSubmatch(name); g != nil {
			key := platformKey(g[1], g[2])
			m.Assets[key] = asset.URL
			m.SHA256[key] = sum
		} else if g := pluginName.FindStringSubmatch(name); g != nil {
			known, ok := KnownPlugins[g[1]]
			if !ok {
				continue
			}
			p := plugins[g[1]]
			if p == nil {
				known.Assets = map[string]Asset{}
				p = &known
				plugins[g[1]] = p
			}
			p.Assets[platformKey(g[2], g[3])] = asset
		} else if g := desktopDebName.FindStringSubmatch(name); g != nil {
			desktopOf(&m).Deb = withAsset(desktopOf(&m).Deb, platformKey("linux", g[1]), asset)
		} else if g := desktopAppName.FindStringSubmatch(name); g != nil {
			desktopOf(&m).AppImage = withAsset(desktopOf(&m).AppImage, "linux-"+g[1], asset)
		}
	}
	if len(m.Assets) == 0 {
		return nil, fmt.Errorf("update: no tend-<os>-<arch> binaries in the checksums")
	}
	if m.Notes == "" {
		return nil, fmt.Errorf("update: a release needs notes, as herdr's manifest does")
	}
	for _, p := range plugins {
		m.Plugins = append(m.Plugins, *p)
	}
	sort.Slice(m.Plugins, func(i, j int) bool { return m.Plugins[i].ID < m.Plugins[j].ID })
	return json.MarshalIndent(m, "", "  ")
}

func desktopOf(m *Manifest) *Desktop {
	if m.Desktop == nil {
		m.Desktop = &Desktop{}
	}
	return m.Desktop
}

func withAsset(m map[string]Asset, key string, a Asset) map[string]Asset {
	if m == nil {
		m = map[string]Asset{}
	}
	m[key] = a
	return m
}

// CheckLatest is herdr's background check: the release a manifest
// publishes, and whether it is newer than the build running. It does not
// download anything. A release without notes is refused, as herdr refuses
// one: the notes are what the user is shown about it.
func CheckLatest(url, running string) (Release, bool, error) {
	m, err := Fetch(url)
	if err != nil {
		return Release{}, false, err
	}
	if !Newer(m.Version, running) {
		return Release{}, false, nil
	}
	if strings.TrimSpace(m.Notes) == "" {
		return Release{}, false, fmt.Errorf("update: %s publishes %s without notes", url, m.Version)
	}
	r, err := ReleaseFor(m)
	if err != nil {
		return Release{}, false, err
	}
	return r, true, nil
}
