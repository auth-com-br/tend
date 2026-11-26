package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"

	"rsc.io/qr"
)

// Linking the owner's WhatsApp number from the window. It was a terminal
// tab running `tend whatsapp link`, which draws the QR code with block
// characters some sixty columns wide: in a pane narrower than that — the
// window's, with its sidebar and dock open — the code wrapped, and no
// phone could read it, which the owner found ("o whats app não tá
// conectando"). The window now asks the daemon itself (its link method,
// which answers with an event per QR code, then the number linked) and
// draws the code as an image, at whatever size it needs.
//
// It is the owner's to do, and never done behind their back: the tab shows
// the warning `tend whatsapp link` prints — the ban WhatsApp can put on the
// number, the conversations read by the agents' providers, the LGPD — and
// links only once the owner has said, there, that they accept it.

// errRiskNotAccepted is a link asked for without the owner accepting the
// warning.
var errRiskNotAccepted = errors.New("the risk was not accepted: nothing was linked")

// WALinkState is a link under way, as the tab draws it.
type WALinkState struct {
	// QR is the code to scan, a row of '1' (dark) and '0' per line; Size
	// its side. Empty until the first code comes, and with a pairing code.
	QR   []string `json:"qr,omitempty"`
	Size int      `json:"size,omitempty"`
	// PairCode is the code to type on the phone, linking by number.
	PairCode string `json:"pairCode,omitempty"`
	// Timeout is how long the code lasts, in seconds; another comes then.
	Timeout int    `json:"timeout,omitempty"`
	Error   string `json:"error,omitempty"`
	// Waiting is the daemon asked and no code come yet.
	Waiting bool `json:"waiting,omitempty"`
}

// qrRows is a code's modules, row by row.
func qrRows(text string) ([]string, int, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]string, code.Size)
	for y := 0; y < code.Size; y++ {
		var b strings.Builder
		for x := 0; x < code.Size; x++ {
			if code.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		rows[y] = b.String()
	}
	return rows, code.Size, nil
}

// startWALink asks the daemon to link, with a QR code or, given the phone
// number, a code to type on the phone; accepted is the owner having
// accepted the warning in the tab.
func (s *Session) startWALink(phone string, accepted bool) error {
	if !accepted {
		return errRiskNotAccepted
	}
	path, err := waSocketPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.wa.linkCancel != nil {
		s.wa.linkCancel()
	}
	s.wa.link, s.wa.linkCancel = &WALinkState{Waiting: true}, cancel
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		defer cancel()
		jid, err := s.waLinkStream(ctx, path, strings.TrimSpace(phone))
		if ctx.Err() != nil {
			return // given up from the tab
		}
		s.mu.Lock()
		if err != nil {
			if s.wa.link != nil {
				s.wa.link.Error, s.wa.link.Waiting = err.Error(), false
			}
			s.mu.Unlock()
			s.stateChanged()
			return
		}
		s.wa.link, s.wa.linkCancel = nil, nil
		s.mu.Unlock()
		s.say("linked " + waNumber(jid) + ": the phone now sends the recent history; it takes a few minutes")
		_ = s.loadWhatsApp()
		s.stateChanged()
	}()
	return nil
}

// waLinkStream is the link call: an event per code, then the number linked.
func (s *Session) waLinkStream(ctx context.Context, path, phone string) (string, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return "", errNoWhatsApp
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	line, err := json.Marshal(waRequest{ID: strconv.FormatInt(waNextID.Add(1), 10), Method: "link", Params: map[string]string{"phone": phone}})
	if err != nil {
		return "", err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return "", err
	}
	r := bufio.NewReaderSize(conn, 1<<16)
	for {
		reply, err := r.ReadBytes('\n')
		if err != nil {
			return "", errors.New("tend-whatsapp's daemon hung up while linking")
		}
		var resp waResponse
		if err := json.Unmarshal(reply, &resp); err != nil {
			return "", err
		}
		if resp.Error != nil {
			return "", errors.New(resp.Error.Message)
		}
		if len(resp.Event) > 0 && string(resp.Event) != "null" {
			var ev struct {
				Type    string `json:"type"`
				Code    string `json:"code"`
				Timeout int    `json:"timeout_seconds"`
				Message string `json:"message"`
			}
			if json.Unmarshal(resp.Event, &ev) != nil {
				continue
			}
			s.waLinkEvent(ev.Type, ev.Code, ev.Message, ev.Timeout)
			continue
		}
		var res struct {
			JID string `json:"jid"`
		}
		_ = json.Unmarshal(resp.Result, &res)
		return res.JID, nil
	}
}

// waLinkEvent shows what the daemon said of the link.
func (s *Session) waLinkEvent(kind, code, message string, timeout int) {
	s.mu.Lock()
	l := s.wa.link
	if l == nil {
		s.mu.Unlock()
		return
	}
	switch kind {
	case "code":
		rows, size, err := qrRows(code)
		if err != nil {
			l.Error = "drawing the QR code: " + err.Error()
		} else {
			l.QR, l.Size, l.Timeout, l.Waiting, l.Error = rows, size, timeout, false, ""
		}
	case "pair_code":
		l.PairCode, l.Waiting = code, false
	case "error":
		l.Error, l.Waiting = message, false
	}
	s.mu.Unlock()
	s.stateChanged()
}

// stopWALink gives a link up.
func (s *Session) stopWALink() {
	s.mu.Lock()
	if s.wa.linkCancel != nil {
		s.wa.linkCancel()
	}
	s.wa.link, s.wa.linkCancel = nil, nil
	s.mu.Unlock()
	s.stateChanged()
}
