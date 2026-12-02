package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// phoneConn is fakeConn with a phone behind it: a chat's whole history,
// which it hands back page by page when asked (as an on-demand history sync
// is kept by wa.Conn), and media it sends again when WhatsApp's servers no
// longer have it.
type phoneConn struct {
	*fakeConn
	st      *store.Store
	history []store.Message // oldest first
	// silent is a phone that does not answer.
	silent bool

	mu       sync.Mutex
	requests int
	retried  []string
}

func (p *phoneConn) FetchOlder(ctx context.Context, before store.Message, count int) (HistoryBatch, error) {
	p.mu.Lock()
	p.requests++
	p.mu.Unlock()
	if p.silent {
		<-ctx.Done()
		return HistoryBatch{}, ErrPhoneSilent
	}
	var older []store.Message
	for _, m := range p.history {
		if m.At.Before(before.At) {
			older = append(older, m)
		}
	}
	if len(older) > count {
		older = older[len(older)-count:]
	}
	b := HistoryBatch{Messages: len(older)}
	for _, m := range older {
		if err := p.st.PutMessages(ctx, m); err != nil {
			return b, err
		}
		if m.Kind == "image" {
			_ = p.st.PutMedia(ctx, store.Media{Chat: m.Chat, ID: m.ID, Kind: "image", Mimetype: "image/jpeg",
				DirectPath: "/old/" + m.ID, MediaKey: []byte("k"), EncSHA256: []byte("e"), SHA256: []byte("s")})
			b.Media++
		}
		if b.Oldest.ID == "" || m.At.Before(b.Oldest.At) {
			b.Oldest = m
		}
	}
	return b, nil
}

// DownloadMedia: what is on an old path is gone from WhatsApp's servers.
func (p *phoneConn) DownloadMedia(ctx context.Context, m store.Media) ([]byte, error) {
	if strings.HasPrefix(m.DirectPath, "/old/") {
		return nil, fmt.Errorf("%w (404)", ErrMediaExpired)
	}
	return p.fakeConn.DownloadMedia(ctx, m)
}

func (p *phoneConn) RetryMedia(_ context.Context, m store.Media, msg store.Message) (store.Media, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.retried = append(p.retried, msg.ID)
	if msg.ID == "gone" {
		return m, ErrMediaGone
	}
	m.DirectPath = "/new/" + msg.ID
	return m, nil
}

// chatWithOldPhotos is a chat kept before tend kept media: its 120 messages
// are in the store, every tenth a photo with no download. The phone has them
// all, with their downloads.
func chatWithOldPhotos(t *testing.T, d *Daemon, fc *fakeConn) *phoneConn {
	t.Helper()
	ctx := context.Background()
	start := time.Now().Add(-72 * time.Hour)
	p := &phoneConn{fakeConn: fc, st: d.Store}
	for i := range 120 {
		m := store.Message{Chat: customer, ID: fmt.Sprintf("m%03d", i), Sender: customer, At: start.Add(time.Duration(i) * time.Minute), Kind: "text", Text: "oi"}
		if i%10 == 0 {
			m.Kind, m.Text = "image", "[image]"
		}
		p.history = append(p.history, m)
		if err := d.Store.PutMessages(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	d.Conn = p
	return p
}

// TestAChatsOldPhotosComeBackWithAReimport: a chat whose photos were kept
// with no download is asked of the phone again, page by page from the
// newest back until the phone has nothing older; its photos then have their
// downloads, and the messages are not doubled. If it regresses, the owner's
// old photos stay out of reach for good.
func TestAChatsOldPhotosComeBackWithAReimport(t *testing.T) {
	c, fc, d := serving(t)
	p := chatWithOldPhotos(t, d, fc)
	ctx := context.Background()
	var r ReimportResult
	if err := c.Call(ctx, "chats.reimport", ReimportParams{Chat: "Maria"}, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || r.MediaBefore != 0 || r.MediaAfter != 12 || r.MediaAll != 12 {
		t.Errorf("reimported %+v", r)
	}
	// 121 messages (the 120 and the one serving keeps) from the newest
	// back: 3 pages of 50 and one that finds nothing.
	if r.Requests != 4 || r.Received != 120 {
		t.Errorf("%d requests, %d messages", r.Requests, r.Received)
	}
	msgs, _ := d.Store.Messages(ctx, customer, 500, "")
	if len(msgs) != 121 {
		t.Errorf("%d messages kept after the reimport, want 121", len(msgs))
	}
	if p.requests != 4 {
		t.Errorf("the phone was asked %d times", p.requests)
	}
}

// TestAPageLimitAndASilentPhoneAreSaid: a reimport bounded to some pages
// says it stopped and is run again for more; a phone that does not answer
// is an error that says so. If it regresses, a half reimport looks whole,
// or a phone left off holds the owner's command for ever.
func TestAPageLimitAndASilentPhoneAreSaid(t *testing.T) {
	c, fc, d := serving(t)
	p := chatWithOldPhotos(t, d, fc)
	ctx := context.Background()
	var r ReimportResult
	if err := c.Call(ctx, "chats.reimport", ReimportParams{Chat: customer, Pages: 1}, &r); err != nil {
		t.Fatal(err)
	}
	if r.Complete || !strings.Contains(r.Note, "run it again") || r.MediaAfter != 5 {
		t.Errorf("one page: %+v", r)
	}

	p.silent = true
	sctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	_, err := d.reimport(sctx, ReimportParams{Chat: customer})
	if err == nil || !strings.Contains(err.Error(), "phone did not answer") {
		t.Errorf("silent phone: %v", err)
	}
}

// TestAnOldPhotoIsAskedOfThePhoneAgain: a photo WhatsApp's servers no longer
// have is asked of the phone, downloaded from the path it answers with, and
// that path kept; one the phone no longer has either says so. media.fetch
// downloads a chat's photos at once and lists what failed. If it regresses,
// a reimported photo older than a few weeks still cannot be opened.
func TestAnOldPhotoIsAskedOfThePhoneAgain(t *testing.T) {
	c, fc, d := serving(t)
	d.MediaDir = filepath.Join(t.TempDir(), "media")
	p := chatWithOldPhotos(t, d, fc)
	ctx := context.Background()
	if err := c.Call(ctx, "chats.reimport", ReimportParams{Chat: customer}, nil); err != nil {
		t.Fatal(err)
	}
	var got MediaResult
	if err := c.Call(ctx, "media.download", MessageParams{Chat: customer, ID: "m010"}, &got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got.Path); err != nil {
		t.Fatalf("the photo: %v", err)
	}
	if m, _ := d.Store.MediaOf(ctx, customer, "m010"); m.DirectPath != "/new/m010" {
		t.Errorf("the new path was not kept: %q", m.DirectPath)
	}

	_ = d.Store.PutMessages(ctx, store.Message{Chat: customer, ID: "gone", Sender: customer, At: time.Now().Add(-100 * time.Hour), Kind: "image", Text: "[image]"})
	_ = d.Store.PutMedia(ctx, store.Media{Chat: customer, ID: "gone", Kind: "image", DirectPath: "/old/gone", MediaKey: []byte("k")})
	var all FetchResult
	if err := c.Call(ctx, "media.fetch", FetchParams{Chat: customer, Kind: "image"}, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Files) != 12 || len(all.Failed) != 1 || all.Failed[0].ID != "gone" || !strings.Contains(all.Failed[0].Error, "phone no longer has") {
		t.Errorf("fetched %d, failed %+v", len(all.Files), all.Failed)
	}
	if all.Dir == "" || !strings.HasPrefix(all.Files[0].Path, all.Dir) {
		t.Errorf("the folder: %q, %q", all.Dir, all.Files[0].Path)
	}
	if len(p.retried) != 13 {
		t.Errorf("the phone was asked for %d photos", len(p.retried))
	}
}
