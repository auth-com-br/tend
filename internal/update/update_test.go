package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// serve publishes a manifest and a binary, so these tests go through real
// HTTP rather than a stand-in for it: what is under test is what happens with
// a server on the other end.
func serve(t *testing.T, version string, binary []byte, sum string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/tend", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(binary)
	})
	mux.HandleFunc("/latest.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":%q,"notes":"fixed things","assets":{%q:%q},"sha256":{%q:%q}}`,
			version, Platform(), base+"/tend", Platform(), sum)
	})
	srv := httptest.NewServer(mux)
	base = srv.URL
	t.Cleanup(srv.Close)
	return srv
}

func sumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// TestAnUpdateIsCheckedDownloadedVerifiedAndInstalled is the whole path. If it
// regresses, an update either does not happen or happens with the wrong bytes,
// and the second is much worse.
func TestAnUpdateIsCheckedDownloadedVerifiedAndInstalled(t *testing.T) {
	binary := []byte("#!/bin/sh\necho new\n")
	srv := serve(t, "b2222222", binary, sumOf(binary))

	m, err := Fetch(srv.URL + "/latest.json")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	release, err := ReleaseFor(m)
	if err != nil {
		t.Fatalf("ReleaseFor: %v", err)
	}
	if release.Version != "b2222222" || release.Notes != "fixed things" {
		t.Fatalf("release = %+v", release)
	}
	if !Differs(release, "a1111111") {
		t.Error("a different published build was not reported as different")
	}
	if Differs(release, "b2222222") {
		t.Error("the build that is running was reported as an update")
	}

	// Installed over a binary that is "running".
	dir := t.TempDir()
	target := filepath.Join(dir, "tend")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	downloaded, err := Download(release, target)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if filepath.Dir(downloaded) != dir {
		t.Errorf("the download landed in %s, not beside the binary it replaces", filepath.Dir(downloaded))
	}
	if err := Install(downloaded, target); err != nil {
		t.Fatalf("Install: %v", err)
	}
	after, err := os.ReadFile(target)
	if err != nil || string(after) != string(binary) {
		t.Fatalf("after installing, the binary is %q, %v", after, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode()&0o111 == 0 {
		t.Errorf("the installed binary is not executable: %v %v", info.Mode(), err)
	}
	// Nothing left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("the directory holds %d files after an install, want 1", len(entries))
	}
}

// TestADownloadThatDoesNotMatchIsThrownAway: the checksum is the only thing
// standing between a manifest and running whatever was served. A mismatch has
// to leave nothing executable behind.
func TestADownloadThatDoesNotMatchIsThrownAway(t *testing.T) {
	binary := []byte("not what the manifest says")
	srv := serve(t, "b2222222", binary, sumOf([]byte("something else")))

	m, err := Fetch(srv.URL + "/latest.json")
	if err != nil {
		t.Fatal(err)
	}
	release, _ := ReleaseFor(m)

	dir := t.TempDir()
	target := filepath.Join(dir, "tend")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Download(release, target); !errors.Is(err, ErrChecksum) {
		t.Fatalf("Download: %v, want ErrChecksum", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("a refused download left %d files behind", len(entries))
	}
	if after, _ := os.ReadFile(target); string(after) != "old" {
		t.Errorf("the binary was replaced by a download that did not match: %q", after)
	}
}

// TestAManifestWithNothingForThisMachineSaysSo, rather than downloading
// something built for another one.
func TestAManifestWithNothingForThisMachineSaysSo(t *testing.T) {
	if _, err := ReleaseFor(Manifest{
		Version: "x", Assets: map[string]string{"plan9-sparc": "http://example/x"},
	}); !errors.Is(err, ErrNoAsset) {
		t.Errorf("err = %v, want ErrNoAsset", err)
	}
	if _, err := Fetch(""); !errors.Is(err, ErrNoManifest) {
		t.Errorf("err = %v, want ErrNoManifest", err)
	}
}

// TestSomethingThatIsNotAManifestIsRefused: the URL is in a settings file and
// can point anywhere, including at a web page.
func TestSomethingThatIsNotAManifestIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer srv.Close()
	_, err := Fetch(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "not a manifest") {
		t.Errorf("err = %v", err)
	}
}

// TestADownloadLargerThanTheBoundIsRefusedAsSuch: the window's AppImage is
// a few hundred megabytes, which the bound must let through, and a download
// past it must be refused saying so, not cut short and reported as a
// checksum that does not match, which reads as tampering.
func TestADownloadLargerThanTheBoundIsRefusedAsSuch(t *testing.T) {
	if maxDownload < 512<<20 {
		t.Errorf("the bound is %d bytes, under the window's AppImage", maxDownload)
	}
	old := maxDownload
	maxDownload = 8
	t.Cleanup(func() { maxDownload = old })
	body := []byte("more than eight bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	h := sha256.Sum256(body)
	target := filepath.Join(t.TempDir(), "tend")
	_, err := Download(Release{URL: srv.URL, SHA256: hex.EncodeToString(h[:])}, target)
	if err == nil || errors.Is(err, ErrChecksum) || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("Download: %v; want it refused as too large", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".tend-update-*")); len(left) > 0 {
		t.Errorf("left %q", left)
	}
}

// shortWaits makes the download's waits short for one test.
func shortWaits(t *testing.T, header, stall time.Duration) {
	t.Helper()
	oldHeader, oldStall := downloadHeaderTimeout, downloadStall
	downloadHeaderTimeout, downloadStall = header, stall
	t.Cleanup(func() { downloadHeaderTimeout, downloadStall = oldHeader, oldStall })
}

// dripServer sends body a byte at a time, every gap, after waiting first.
func dripServer(t *testing.T, body []byte, first, gap time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wait := func(d time.Duration) bool {
			select {
			case <-r.Context().Done():
				return false
			case <-time.After(d):
				return true
			}
		}
		if !wait(first) {
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.WriteHeader(http.StatusOK)
		for i := range body {
			if _, err := w.Write(body[i : i+1]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			if !wait(gap) {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestASlowDownloadThatKeepsComingFinishes: the window's AppImage is a few
// hundred megabytes, and a slow link takes longer than any fixed limit on
// the whole download. A download that keeps arriving must finish however
// long it takes; only one that stops arriving fails. If it regresses,
// everyone on a slow link fails every update at "download".
func TestASlowDownloadThatKeepsComingFinishes(t *testing.T) {
	shortWaits(t, time.Second, 300*time.Millisecond)
	body := []byte("a slow but steady file")
	srv := dripServer(t, body, 0, 50*time.Millisecond) // ~1.1 s in all, past the stall wait
	h := sha256.Sum256(body)
	got, err := Download(Release{URL: srv.URL, SHA256: hex.EncodeToString(h[:])}, filepath.Join(t.TempDir(), "tend"))
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if b, _ := os.ReadFile(got); string(b) != string(body) {
		t.Errorf("downloaded %q", b)
	}
}

// TestAStalledDownloadFails: a download that stops arriving, or a server
// that never answers, must fail saying so, rather than hold the update (and
// the window's lock) forever.
func TestAStalledDownloadFails(t *testing.T) {
	shortWaits(t, 300*time.Millisecond, 300*time.Millisecond)
	body := []byte("ab")
	h := sha256.Sum256(body)
	stalled := dripServer(t, body, 0, 3*time.Second)
	target := filepath.Join(t.TempDir(), "tend")
	if _, err := Download(Release{URL: stalled.URL, SHA256: hex.EncodeToString(h[:])}, target); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("a stalled body: %v; want it to have stopped", err)
	}
	silent := dripServer(t, body, 3*time.Second, 0)
	if _, err := Download(Release{URL: silent.URL, SHA256: hex.EncodeToString(h[:])}, target); err == nil {
		t.Error("a server that never answered: no error")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".tend-update-*")); len(left) > 0 {
		t.Errorf("left %q", left)
	}
}
