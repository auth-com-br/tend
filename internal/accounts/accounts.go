// Package accounts keeps an error server or a tracker account: it tries the
// token, keeps it — in the system keyring when there is one, else in the
// settings file, readable by its owner alone — and writes the source to the
// settings file as the one in use.
//
// It was the TUI's errors and tickets panels' connect boxes
// (cmd/tend/tui_errors.go, tui_tickets.go); tend-desktop's tabs connect the
// same way, so the steps live here once and both clients write the same
// settings for the same account.
package accounts

import (
	"errors"
	"fmt"
	"strings"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/glitchtip"
	"github.com/auth-com-br/tend/internal/keyring"
	"github.com/auth-com-br/tend/internal/tickets"
)

// Kept is an account connected and written down.
type Kept struct {
	// Name is the source's name in the settings file.
	Name string
	// Value is what the settings file holds for the token: a reference to
	// the keyring, or the token itself.
	Value string
	// Keyring is the keyring entry the token went to, "" when it went to
	// the file.
	Keyring string
	// Legacy is an error server kept in [errors] itself, tend's older shape.
	Legacy bool
	// Orgs is how many organizations an error server's token reaches.
	Orgs int
	// Who is who a tracker's token signs in as.
	Who string
}

// ErrBothNeeded is an error server with no address or no token.
var ErrBothNeeded = errors.New("a server and a token, both")

// keep puts a token in the keyring under name when it can, and says what
// the settings file is to hold for it.
func keep(name, token string) (value, kept string) {
	if !keyring.Available() {
		return token, ""
	}
	if keyring.Set(name, token) != nil {
		return token, ""
	}
	return keyring.Ref(name), name
}

// ErrorServer tries a GlitchTip or Sentry server with a token and, only
// when it takes it, keeps both and makes it the server in use. A server
// already kept under that address gets the new token.
func ErrorServer(cfg config.Config, url, token string) (Kept, error) {
	url, token = strings.TrimRight(strings.TrimSpace(url), "/"), strings.TrimSpace(token)
	if url == "" || url == "https:" || url == "http:" || token == "" {
		return Kept{}, ErrBothNeeded
	}
	src := errorSourceFor(cfg, url)
	orgs, err := glitchtip.New(url, token).Orgs()
	if err != nil {
		return Kept{}, err
	}
	value, kept := keep("glitchtip:"+src.Name, token)
	if src.Legacy {
		err = config.Set("errors", "token", config.Quote(value))
	} else {
		section := "errors.sources." + src.Name
		if err = config.Set(section, "url", config.Quote(url)); err == nil {
			err = config.Set(section, "token", config.Quote(value))
		}
	}
	if err == nil {
		err = config.Set("errors", "source", config.Quote(src.Name))
	}
	if err != nil {
		return Kept{}, err
	}
	return Kept{Name: src.Name, Value: value, Keyring: kept, Legacy: src.Legacy, Orgs: len(orgs)}, nil
}

// errorSourceFor is the source a server's address is kept under: the one
// already kept there, else a new name made from the address.
func errorSourceFor(cfg config.Config, url string) config.NamedErrorSource {
	for _, s := range cfg.ErrorSources() {
		if strings.TrimRight(s.URL, "/") == url {
			return s
		}
	}
	if cfg.Errors.URL != "" && strings.TrimRight(cfg.Errors.URL, "/") == url {
		// Kept in [errors] with no token yet (TEND_GLITCHTIP_TOKEN unset).
		return config.NamedErrorSource{Name: config.ErrorSourceName(url), Legacy: true}
	}
	base := config.ErrorSourceName(url)
	name := base
	taken := func(n string) bool {
		if _, ok := cfg.Errors.Sources[n]; ok {
			return true
		}
		return cfg.Errors.URL != "" && config.ErrorSourceName(cfg.Errors.URL) == n
	}
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return config.NamedErrorSource{Name: name}
}

// Tracker tries a tracker account and, only when the tracker takes the
// token, keeps it and makes it the account in use. Jira needs its site; the
// others their token alone.
func Tracker(cfg config.Config, acct tickets.Account) (Kept, error) {
	acct.Token = strings.TrimSpace(acct.Token)
	if acct.Kind == tickets.Jira {
		acct.URL = strings.TrimRight(strings.TrimSpace(acct.URL), "/")
		acct.Email = strings.TrimSpace(acct.Email)
		if acct.URL == "" || acct.URL == "https:" || acct.URL == "http:" {
			return Kept{}, errors.New("Jira needs its site's address")
		}
	} else {
		acct.URL, acct.Email = "", ""
	}
	if acct.Token == "" {
		return Kept{}, errors.New("a token, please")
	}
	client, err := tickets.New(acct)
	if err != nil {
		return Kept{}, err
	}
	who, err := client.WhoAmI()
	if err != nil {
		return Kept{}, err
	}
	kind := string(acct.Kind)
	name := TrackerSourceName(cfg, kind, who, acct.URL)
	value, kept := keep("tickets:"+name, acct.Token)
	section := "tickets.sources." + name
	for _, kv := range [][2]string{{"kind", kind}, {"url", acct.URL}, {"email", acct.Email}, {"token", value}} {
		if kv[1] == "" && kv[0] != "token" {
			continue
		}
		if err = config.Set(section, kv[0], config.Quote(kv[1])); err != nil {
			return Kept{}, err
		}
	}
	if err = config.Set("tickets", "source", config.Quote(name)); err != nil {
		return Kept{}, err
	}
	return Kept{Name: name, Value: value, Keyring: kept, Who: who}, nil
}

// TrackerSourceName is the name an account is kept under: its tracker, and
// who it signs in as or the site, made a bare TOML key and unique.
func TrackerSourceName(cfg config.Config, kind, who, site string) string {
	base := kind + "-" + config.ErrorSourceName(who)
	if kind == string(tickets.Jira) && site != "" {
		base = kind + "-" + config.ErrorSourceName(site)
	}
	name := base
	for i := 2; ; i++ {
		if _, taken := cfg.Tickets.Sources[name]; !taken {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}
