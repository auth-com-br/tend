package wa

import (
	"context"
	"errors"
	"fmt"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/auth-com-br/tend/whatsapp/internal/daemon"
	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// Asking the phone again, as WhatsApp Web does when a chat is scrolled back
// past what it has, or an old photo is opened:
//
//   - FetchOlder asks for a chat's messages before one it has (an on-demand
//     history sync, which the phone answers with an events.HistorySync of
//     type ON_DEMAND). It is how a chat kept before tend kept media
//     (the photos of a chat synced on 2026-11-26, before images' downloads
//     were kept on the 28th) gets what it takes to download them.
//   - RetryMedia asks the phone to upload a media again, when WhatsApp's
//     servers no longer have it (a download answered 404 or 410): the phone
//     answers with an events.MediaRetry carrying the new path. It works while
//     the phone still has the file.
//
// Both answers arrive as events, so each request waits on a channel that the
// event handler fills.

var (
	_ daemon.HistoryFetcher = (*Conn)(nil)
	_ daemon.MediaRetrier   = (*Conn)(nil)
)

// FetchOlder asks the phone for up to count of chat's messages before
// before, and waits for them to be kept. Only one request per chat waits at
// a time.
func (c *Conn) FetchOlder(ctx context.Context, before store.Message, count int) (daemon.HistoryBatch, error) {
	cli := c.current()
	if cli.Store.ID == nil {
		return daemon.HistoryBatch{}, errors.New("no number is linked")
	}
	if !cli.IsConnected() {
		return daemon.HistoryBatch{}, errors.New("WhatsApp is not connected")
	}
	chat, err := types.ParseJID(before.Chat)
	if err != nil {
		return daemon.HistoryBatch{}, err
	}
	key := chat.ToNonAD().String()
	ch := make(chan daemon.HistoryBatch, 1)
	c.waitMu.Lock()
	if c.historyWaits == nil {
		c.historyWaits = map[string]chan daemon.HistoryBatch{}
	}
	c.historyWaits[key] = ch
	c.waitMu.Unlock()
	defer func() {
		c.waitMu.Lock()
		if c.historyWaits[key] == ch {
			delete(c.historyWaits, key)
		}
		c.waitMu.Unlock()
	}()

	info := &types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, IsFromMe: before.FromMe},
		ID:            before.ID,
		Timestamp:     before.At,
	}
	if _, err := cli.SendPeerMessage(ctx, cli.BuildHistorySyncRequest(info, count)); err != nil {
		return daemon.HistoryBatch{}, fmt.Errorf("asking the phone for the history: %w", err)
	}
	select {
	case b := <-ch:
		return b, nil
	case <-ctx.Done():
		return daemon.HistoryBatch{}, daemon.ErrPhoneSilent
	}
}

// historyArrived hands an on-demand batch to the request waiting for its
// chat. An empty answer names no chat, and goes to every request waiting:
// one at a time is the rule (daemon.reimport), so it is that one's.
func (c *Conn) historyArrived(e *events.HistorySync, batches map[string]daemon.HistoryBatch) {
	if e.Data.GetSyncType() != waHistorySync.HistorySync_ON_DEMAND {
		return
	}
	c.waitMu.Lock()
	defer c.waitMu.Unlock()
	if len(batches) == 0 {
		for _, ch := range c.historyWaits {
			select {
			case ch <- daemon.HistoryBatch{}:
			default:
			}
		}
		return
	}
	for chat, b := range batches {
		if ch, ok := c.historyWaits[chat]; ok {
			select {
			case ch <- b:
			default:
			}
		}
	}
}

// RetryMedia asks the phone to upload msg's media again and answers with
// where it now is.
func (c *Conn) RetryMedia(ctx context.Context, m store.Media, msg store.Message) (store.Media, error) {
	cli := c.current()
	if cli.Store.ID == nil {
		return m, errors.New("no number is linked")
	}
	chat, err := types.ParseJID(msg.Chat)
	if err != nil {
		return m, err
	}
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, IsFromMe: msg.FromMe, IsGroup: chat.Server == types.GroupServer},
		ID:            msg.ID,
	}
	if info.IsGroup && msg.Sender != "" {
		if sender, err := types.ParseJID(msg.Sender); err == nil {
			info.Sender = sender
		}
	}
	ch := make(chan *events.MediaRetry, 1)
	c.waitMu.Lock()
	if c.retryWaits == nil {
		c.retryWaits = map[string]chan *events.MediaRetry{}
	}
	c.retryWaits[msg.ID] = ch
	c.waitMu.Unlock()
	defer func() {
		c.waitMu.Lock()
		if c.retryWaits[msg.ID] == ch {
			delete(c.retryWaits, msg.ID)
		}
		c.waitMu.Unlock()
	}()

	if err := cli.SendMediaRetryReceipt(ctx, info, m.MediaKey); err != nil {
		return m, fmt.Errorf("asking the phone for the media again: %w", err)
	}
	var evt *events.MediaRetry
	select {
	case evt = <-ch:
	case <-ctx.Done():
		return m, daemon.ErrPhoneSilent
	}
	notif, err := whatsmeow.DecryptMediaRetryNotification(evt, m.MediaKey)
	if errors.Is(err, whatsmeow.ErrMediaNotAvailableOnPhone) {
		return m, fmt.Errorf("%w (WhatsApp: not available on the phone)", daemon.ErrMediaGone)
	}
	if err != nil {
		return m, err
	}
	switch notif.GetResult() {
	case waMmsRetry.MediaRetryNotification_SUCCESS:
	case waMmsRetry.MediaRetryNotification_NOT_FOUND:
		return m, fmt.Errorf("%w (the phone: file not found)", daemon.ErrMediaGone)
	default:
		return m, fmt.Errorf("the phone could not send it again (%s)", notif.GetResult())
	}
	if notif.GetDirectPath() == "" {
		return m, errors.New("the phone answered with no new path")
	}
	m.DirectPath = notif.GetDirectPath()
	return m, nil
}

func (c *Conn) retryArrived(e *events.MediaRetry) {
	c.waitMu.Lock()
	defer c.waitMu.Unlock()
	if ch, ok := c.retryWaits[e.MessageID]; ok {
		select {
		case ch <- e:
		default:
		}
	}
}
