package daemon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg" // WhatsApp's previews are JPEG
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Profile pictures, for tend-desktop's chat lists (the owner asked for them
// "para ficar bonito"). WhatsApp Web shows every contact's photo; this asks
// for them the same way, but slowly: one at a time, a pause between them, only
// for the chats a list shows, and again only when the picture may have
// changed. A burst of hundreds of picture queries from a companion device is
// not what WhatsApp Web does, and the number is the owner's.
//
// Each picture is kept as a small PNG cut to a circle, so the window shows it
// as it is, with no mask: Qt Quick clips to rectangles, and a mask effect would
// be one more thing per row to draw.

// AvatarFetcher is a connection that can read profile pictures. ErrNoPicture
// is a chat with none, or one hidden from this number by its privacy setting.
// Unchanged reports that the picture with the id given is still the one.
type AvatarFetcher interface {
	ProfilePicture(ctx context.Context, jid, knownID string) (id string, jpeg []byte, err error)
}

var (
	// ErrNoPicture: no photo, or not one this number may see.
	ErrNoPicture = errors.New("no profile picture")
	// ErrPictureUnchanged: the photo is still the one with the id asked about.
	ErrPictureUnchanged = errors.New("profile picture unchanged")
)

// How often a picture is asked about again: one that exists, to see whether
// it changed (the answer is a few bytes when it did not); one there is none
// of, in case the person sets one or lets the owner see it.
const (
	avatarRecheck   = 3 * 24 * time.Hour
	noAvatarRecheck = 24 * time.Hour
	avatarPause     = 1500 * time.Millisecond
	avatarQueueMax  = 200
	avatarSize      = 96
)

// AvatarsParams asks for the pictures of some chats.
type AvatarsParams struct {
	Chats []string `json:"chats"`
}

// AvatarsResult is each chat's picture file that is kept now. A chat missing
// from it has none yet: asked about in the background, it is in a later
// answer.
type AvatarsResult struct {
	Avatars map[string]string `json:"avatars"`
}

// avatarMeta is what is kept beside each picture: its id at WhatsApp, when it
// was asked about, and whether there was one.
type avatarMeta struct {
	ID   string    `json:"id,omitempty"`
	At   time.Time `json:"at"`
	None bool      `json:"none,omitempty"`
}

type avatars struct {
	dir   string
	fetch AvatarFetcher
	now   func() time.Time
	pause time.Duration

	mu      sync.Mutex
	queued  map[string]bool
	queue   chan string
	started bool
}

func newAvatars(dir string, f AvatarFetcher) *avatars {
	return &avatars{dir: dir, fetch: f, now: time.Now, pause: avatarPause, queued: map[string]bool{}, queue: make(chan string, avatarQueueMax)}
}

// key is a chat's file name: a hash, so a JID's characters never reach a path.
func (a *avatars) key(jid string) string {
	h := sha256.Sum256([]byte(jid))
	return hex.EncodeToString(h[:12])
}

func (a *avatars) meta(jid string) (avatarMeta, bool) {
	var m avatarMeta
	b, err := os.ReadFile(filepath.Join(a.dir, a.key(jid)+".json"))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

// get answers with the pictures kept and queues the ones missing or due.
func (a *avatars) get(chats []string) AvatarsResult {
	out := AvatarsResult{Avatars: map[string]string{}}
	for _, jid := range chats {
		if jid == "" {
			continue
		}
		m, ok := a.meta(jid)
		png := filepath.Join(a.dir, a.key(jid)+".png")
		if ok && !m.None {
			if _, err := os.Stat(png); err == nil {
				out.Avatars[jid] = png
			}
		}
		due := !ok || a.now().Sub(m.At) > avatarRecheck || (m.None && a.now().Sub(m.At) > noAvatarRecheck)
		if due {
			a.enqueue(jid)
		}
	}
	return out
}

func (a *avatars) enqueue(jid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.queued[jid] {
		return
	}
	select {
	case a.queue <- jid:
		a.queued[jid] = true
	default:
		// Full: the rest are asked for the next time a list asks.
	}
}

// run fetches the queue, one picture at a time, until ctx ends.
func (a *avatars) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case jid := <-a.queue:
			a.refresh(ctx, jid)
			a.mu.Lock()
			delete(a.queued, jid)
			a.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(a.pause):
			}
		}
	}
}

func (a *avatars) refresh(ctx context.Context, jid string) {
	m, _ := a.meta(jid)
	known := ""
	if !m.None {
		known = m.ID
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	id, raw, err := a.fetch.ProfilePicture(c, jid, known)
	switch {
	case errors.Is(err, ErrPictureUnchanged):
		m.At = a.now()
	case errors.Is(err, ErrNoPicture):
		_ = os.Remove(filepath.Join(a.dir, a.key(jid)+".png"))
		m = avatarMeta{At: a.now(), None: true}
	case err != nil:
		// Not connected, a timeout: nothing written, so it is due again the
		// next time a list asks.
		return
	default:
		out, err := circle(raw, avatarSize)
		if err != nil {
			m = avatarMeta{At: a.now(), None: true}
			break
		}
		if err := writeAtomic(filepath.Join(a.dir, a.key(jid)+".png"), out); err != nil {
			return
		}
		m = avatarMeta{ID: id, At: a.now()}
	}
	b, _ := json.Marshal(m)
	_ = writeAtomic(filepath.Join(a.dir, a.key(jid)+".json"), b)
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// circle is the picture scaled to size×size and cut to a circle, as a PNG
// with the corners transparent. Scaling is a plain box filter: a 96-pixel
// preview shown at 34 or 44 pixels needs nothing better, and the standard
// library has no resampler.
func circle(raw []byte, size int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	if side == 0 {
		return nil, errors.New("empty picture")
	}
	// the centred square of the picture, averaged into size×size
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	r := float64(size) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// coverage of the pixel by the circle, sampled 4×4 for a smooth edge
			in := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					dx := float64(x) + (float64(sx)+0.5)/4 - r
					dy := float64(y) + (float64(sy)+0.5)/4 - r
					if dx*dx+dy*dy <= r*r {
						in++
					}
				}
			}
			if in == 0 {
				continue
			}
			sx0, sy0 := x0+x*side/size, y0+y*side/size
			sx1, sy1 := max(x0+(x+1)*side/size, sx0+1), max(y0+(y+1)*side/size, sy0+1)
			var rr, gg, bb, n uint64
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					c := color.NRGBAModel.Convert(src.At(xx, yy)).(color.NRGBA)
					rr, gg, bb, n = rr+uint64(c.R), gg+uint64(c.G), bb+uint64(c.B), n+1
				}
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: uint8(rr / n), G: uint8(gg / n), B: uint8(bb / n), A: uint8(255 * in / 16)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
