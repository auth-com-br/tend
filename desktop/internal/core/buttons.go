package core

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"time"
)

// The window's own title bar puts its buttons where the desktop puts every
// window's: GNOME's button-layout ("close,minimize,maximize:" is a Mac's
// left side, "appmenu:minimize,maximize,close" the usual right), read as
// the window opens and followed as it changes. The setting is GNOME's, and
// the desktop portal hands it to whoever asks, so it is read from gsettings
// and, without it, from the portal; neither there, the buttons go right.

// ButtonLayout is the title bar's buttons on each side, in order: close,
// minimize and maximize, the ones the window draws.
type ButtonLayout struct {
	Left  []string `json:"left"`
	Right []string `json:"right"`
}

// defaultButtons is the layout with nothing said: right, as most desktops'.
var defaultButtons = ButtonLayout{Left: []string{}, Right: []string{"minimize", "maximize", "close"}}

// ParseButtonLayout reads a button-layout: the left side, a colon, the
// right side, each a comma list. What the window does not draw (appmenu,
// icon, spacer) is left out, and a button named twice is drawn once. A
// layout with no colon is all left, as mutter reads it; one naming no
// button the window draws is the default, so the window can still close.
func ParseButtonLayout(s string) ButtonLayout {
	s = strings.Trim(strings.TrimSpace(s), `'"`)
	left, right, _ := strings.Cut(s, ":")
	seen := map[string]bool{}
	side := func(list string) []string {
		out := []string{}
		for _, b := range strings.Split(list, ",") {
			b = strings.TrimSpace(b)
			if (b == "close" || b == "minimize" || b == "maximize") && !seen[b] {
				seen[b] = true
				out = append(out, b)
			}
		}
		return out
	}
	l := ButtonLayout{Left: side(left), Right: side(right)}
	if len(l.Left)+len(l.Right) == 0 {
		return defaultButtons
	}
	return l
}

const (
	buttonSchema = "org.gnome.desktop.wm.preferences"
	buttonKey    = "button-layout"
)

// readButtonLayout asks gsettings, then the desktop portal.
func readButtonLayout(ctx context.Context) (string, bool) {
	if out, err := exec.CommandContext(ctx, "gsettings", "get", buttonSchema, buttonKey).Output(); err == nil {
		return strings.TrimSpace(string(out)), true
	}
	// gdbus prints the portal's answer as (<<'close,minimize,maximize:'>>,).
	out, err := exec.CommandContext(ctx, "gdbus", "call", "--session", "--dest", "org.freedesktop.portal.Desktop",
		"--object-path", "/org/freedesktop/portal/desktop", "--method", "org.freedesktop.portal.Settings.ReadOne",
		buttonSchema, buttonKey).Output()
	if err != nil {
		return "", false
	}
	v := strings.TrimSpace(string(out))
	if i, j := strings.IndexByte(v, '\''), strings.LastIndexByte(v, '\''); i >= 0 && j > i {
		return v[i+1 : j], true
	}
	return "", false
}

// WatchButtonLayout reads the desktop's button layout into the window, and
// follows it while the session is open: gsettings monitor prints a line at
// each change. Without gsettings the layout read once stands.
func (s *Session) WatchButtonLayout() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if v, ok := readButtonLayout(ctx); ok {
		s.setButtons(ParseButtonLayout(v))
	}
	cancel()
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-s.done
			cancel()
		}()
		cmd := exec.CommandContext(ctx, "gsettings", "monitor", buttonSchema, buttonKey)
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return
		}
		defer func() { _ = cmd.Wait() }()
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			// "button-layout: 'close,minimize,maximize:'"
			if _, v, ok := strings.Cut(lines.Text(), ":"); ok {
				s.setButtons(ParseButtonLayout(v))
			}
		}
	}()
}

func (s *Session) setButtons(l ButtonLayout) {
	s.mu.Lock()
	s.buttons = l
	s.mu.Unlock()
	s.stateChanged()
}

func (s *Session) buttonsLocked() ButtonLayout {
	if s.buttons.Left == nil && s.buttons.Right == nil {
		return defaultButtons
	}
	return s.buttons
}
