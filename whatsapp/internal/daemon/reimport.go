package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// Reimporting a chat: asking the phone for its messages again, page by page
// from the newest back, so that what was kept before tend kept media — the
// photos, videos and documents of a chat synced early on — gets what it
// takes to download them. The messages are kept as they were (PutMessages
// updates, never duplicates), and the phone must be online to answer.
//
// The owner's case (2026-12-01): a chat's old photos, 67 of them, kept as
// "[image]" with no download, because the history arrived on 2026-11-26 and
// images' downloads were kept from the 28th.

// HistoryFetcher is a connection that asks the phone for older messages
// (wa.Conn). Apart from Conn so a stand-in need not have it.
type HistoryFetcher interface {
	FetchOlder(ctx context.Context, before store.Message, count int) (HistoryBatch, error)
}

// MediaRetrier is a connection that asks the phone to upload a media again,
// once WhatsApp's servers no longer have it (wa.Conn).
type MediaRetrier interface {
	RetryMedia(ctx context.Context, m store.Media, msg store.Message) (store.Media, error)
}

// HistoryBatch is what one request brought: how many messages, how many of
// them with a download kept, and the oldest, where the next page starts.
type HistoryBatch struct {
	Messages int
	Media    int
	Oldest   store.Message
}

var (
	// ErrPhoneSilent is a request the phone did not answer in time: it is
	// off, without internet, or WhatsApp is closed on it.
	ErrPhoneSilent = errors.New("the phone did not answer: it needs to be on, online, with WhatsApp working")
	// ErrMediaExpired is a download WhatsApp's servers no longer have.
	ErrMediaExpired = errors.New("WhatsApp's servers no longer have this media")
	// ErrMediaGone is a media the phone no longer has either.
	ErrMediaGone = errors.New("the phone no longer has this media (deleted there, or never downloaded on it)")
	// ErrReimporting is a reimport asked while another runs.
	ErrReimporting = errors.New("a chat is being reimported already; wait for it to end")
)

// reimportPage is how many messages one request asks for: what whatsmeow
// recommends, and what WhatsApp Web asks for when a chat is scrolled back.
const reimportPage = 50

// pageWait is how long the phone has to answer one request.
const pageWait = 90 * time.Second

type (
	ReimportParams struct {
		Chat string `json:"chat"`
		// Pages bounds the requests (of 50 messages each); 0 is until the
		// phone has nothing older, up to maxReimportPages.
		Pages int `json:"pages,omitempty"`
	}
	ReimportResult struct {
		Chat     store.Chat `json:"chat"`
		Requests int        `json:"requests"`
		Received int        `json:"received"`
		// MediaBefore and MediaAfter are the chat's media with a download
		// kept, before and after; MediaAll its media messages.
		MediaBefore int `json:"media_before"`
		MediaAfter  int `json:"media_after"`
		MediaAll    int `json:"media_all"`
		// Complete is that the phone had nothing older; otherwise Note
		// says why it stopped.
		Complete bool   `json:"complete"`
		Note     string `json:"note,omitempty"`
	}
	FetchParams struct {
		Chat string `json:"chat"`
		// Kind is "image", "video", "audio", "document", "sticker", or ""
		// for all of them.
		Kind string `json:"kind,omitempty"`
	}
	FetchResult struct {
		Chat   store.Chat    `json:"chat"`
		Dir    string        `json:"dir"`
		Files  []MediaResult `json:"files"`
		Failed []FetchFailed `json:"failed,omitempty"`
	}
	FetchFailed struct {
		ID    string    `json:"id"`
		At    time.Time `json:"at"`
		Error string    `json:"error"`
	}
)

// maxReimportPages bounds a reimport: 200 pages are 10,000 messages.
const maxReimportPages = 200

func (d *Daemon) reimport(ctx context.Context, p ReimportParams) (ReimportResult, error) {
	f, ok := d.Conn.(HistoryFetcher)
	if !ok {
		return ReimportResult{}, errors.New("this daemon cannot ask the phone for history")
	}
	if !d.reimporting.TryLock() {
		return ReimportResult{}, ErrReimporting
	}
	defer d.reimporting.Unlock()

	c, err := d.Store.ResolveChat(ctx, p.Chat)
	if err != nil {
		return ReimportResult{}, err
	}
	r := ReimportResult{Chat: c}
	if r.MediaBefore, r.MediaAll, err = d.Store.MediaCount(ctx, c.JID); err != nil {
		return r, err
	}
	newest, err := d.Store.Messages(ctx, c.JID, 1, "")
	if err != nil {
		return r, err
	}
	if len(newest) == 0 {
		return r, fmt.Errorf("nothing of %s is kept to start from", c.Name)
	}
	pages := p.Pages
	if pages <= 0 || pages > maxReimportPages {
		pages = maxReimportPages
	}
	anchor := newest[0]
	for r.Requests < pages {
		pctx, cancel := context.WithTimeout(ctx, pageWait)
		b, err := f.FetchOlder(pctx, anchor, reimportPage)
		cancel()
		r.Requests++
		if err != nil {
			if r.Received == 0 {
				return r, err
			}
			r.Note = "stopped: " + err.Error()
			break
		}
		r.Received += b.Messages
		if b.Messages == 0 || b.Oldest.ID == "" || b.Oldest.ID == anchor.ID {
			r.Complete = true
			break
		}
		anchor = b.Oldest
	}
	if !r.Complete && r.Note == "" {
		r.Note = fmt.Sprintf("stopped after %d requests; run it again for older messages", r.Requests)
	}
	r.MediaAfter, r.MediaAll, err = d.Store.MediaCount(ctx, c.JID)
	return r, err
}

// fetch downloads every media of a kind in a chat, the ones kept already
// taken as they are.
func (d *Daemon) fetch(ctx context.Context, p FetchParams) (FetchResult, error) {
	c, err := d.Store.ResolveChat(ctx, p.Chat)
	if err != nil {
		return FetchResult{}, err
	}
	msgs, err := d.Store.MessagesOfKind(ctx, c.JID, p.Kind)
	if err != nil {
		return FetchResult{}, err
	}
	r := FetchResult{Chat: c, Dir: d.chatMediaDir(c.JID)}
	for _, m := range msgs {
		got, err := d.download(ctx, c.JID, m.ID)
		if err != nil {
			r.Failed = append(r.Failed, FetchFailed{ID: m.ID, At: m.At, Error: err.Error()})
			continue
		}
		r.Files = append(r.Files, got)
	}
	return r, nil
}

// retryDownload asks the phone for a media WhatsApp's servers lost, keeps
// its new path, and downloads it from there.
func (d *Daemon) retryDownload(ctx context.Context, media store.Media, msg store.Message) ([]byte, error) {
	rt, ok := d.Conn.(MediaRetrier)
	if !ok {
		return nil, ErrMediaExpired
	}
	rctx, cancel := context.WithTimeout(ctx, pageWait)
	fresh, err := rt.RetryMedia(rctx, media, msg)
	cancel()
	if err != nil {
		return nil, err
	}
	if err := d.Store.PutMedia(ctx, fresh); err != nil {
		return nil, err
	}
	return d.Conn.DownloadMedia(ctx, fresh)
}
