package prefs

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/auth-com-br/tend/internal/transport"
)

// The company a client last chose for a session, and the space last shown
// in each company, are what one person was looking at: kept by the client,
// never sent. They are kept in two small files of the state directory,
// read by the terminal and the window alike, so either one opens on the
// company the other left — as the folded groups are (Path), and for the
// same reason: two clients of one person showing two different lists of
// spaces for the same session was a surprise, not a feature.
//
// A session of this computer keeps the files the terminal has always kept
// them in ("company-<session>"); a session on another machine, which only
// the window opens, has its own, named by a hash of the host and the
// session as Path's are, since the ids are that session's.

// companyName is the file's name for a session, "" when there is no
// session to name it after.
func companyName(prefix, host, session string) string {
	if session == "" {
		return ""
	}
	if host == "" {
		return prefix + session
	}
	hash := uint64(0xcbf29ce484222325)
	for _, b := range []byte(host + "\x00" + session) {
		hash ^= uint64(b)
		hash *= 0x100000001b3
	}
	return fmt.Sprintf("%sssh-%016x", prefix, hash)
}

func companyPath(prefix, host, session string) string {
	name := companyName(prefix, host, session)
	if name == "" {
		return ""
	}
	dir, err := transport.StateDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

// LoadCompany is the company last chosen for a session, zero for none.
func LoadCompany(host, session string) uint64 {
	path := companyPath("company-", host, session)
	if path == "" {
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	id, _ := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	return id
}

// SaveCompany writes the choice down; zero removes the file. Failing to is
// not worth telling the person about: the choice still holds until the
// client is closed.
func SaveCompany(host, session string, id uint64) {
	path := companyPath("company-", host, session)
	if path == "" {
		return
	}
	if id == 0 {
		_ = os.Remove(path)
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, []byte(strconv.FormatUint(id, 10)+"\n"), 0o600)
}

// LoadCompanySpaces is the space last shown in each company of a session:
// one "company space" pair a line. Company zero is every space.
func LoadCompanySpaces(host, session string) map[uint64]uint64 {
	out := make(map[uint64]uint64)
	path := companyPath("company-spaces-", host, session)
	if path == "" {
		return out
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		c, err1 := strconv.ParseUint(f[0], 10, 64)
		w, err2 := strconv.ParseUint(f[1], 10, 64)
		if err1 == nil && err2 == nil && w != 0 {
			out[c] = w
		}
	}
	return out
}

// SaveCompanySpaces writes the spaces down; as with the company chosen, a
// failure is not worth telling the person about.
func SaveCompanySpaces(host, session string, spaces map[uint64]uint64) {
	path := companyPath("company-spaces-", host, session)
	if path == "" {
		return
	}
	ids := make([]uint64, 0, len(spaces))
	for c := range spaces {
		ids = append(ids, c)
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, c := range ids {
		b.WriteString(strconv.FormatUint(c, 10) + " " + strconv.FormatUint(spaces[c], 10) + "\n")
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, []byte(b.String()), 0o600)
}
