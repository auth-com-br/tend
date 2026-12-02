package daemon

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"sync"
	"testing"
	"time"
)

type fakePictures struct {
	mu    sync.Mutex
	asked []string // "jid|knownID"
	reply func(jid, known string) (string, []byte, error)
}

func (f *fakePictures) ProfilePicture(_ context.Context, jid, known string) (string, []byte, error) {
	f.mu.Lock()
	f.asked = append(f.asked, jid+"|"+known)
	f.mu.Unlock()
	return f.reply(jid, known)
}

// aJPEG is a w×h picture, red on the left half and blue on the right.
func aJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{R: 220, A: 255}
			if x >= w/2 {
				c = color.RGBA{B: 220, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// drain runs the queue until it is empty.
func drain(a *avatars) {
	for {
		select {
		case jid := <-a.queue:
			a.refresh(context.Background(), jid)
			a.mu.Lock()
			delete(a.queued, jid)
			a.mu.Unlock()
		default:
			return
		}
	}
}

// TestAChatsPictureIsFetchedOnceAndKept: the first list asks and gets none
// yet; once fetched, the picture is a file the next list gets, and it is not
// asked for again until it may have changed. If it regresses, every refresh
// of the window asks WhatsApp for every picture again.
func TestAChatsPictureIsFetchedOnceAndKept(t *testing.T) {
	f := &fakePictures{reply: func(string, string) (string, []byte, error) { return "pic1", aJPEG(t, 120, 90), nil }}
	a := newAvatars(t.TempDir(), f)
	if got := a.get([]string{"5511@s.whatsapp.net"}); len(got.Avatars) != 0 {
		t.Fatalf("a picture before any was fetched: %v", got)
	}
	drain(a)
	got := a.get([]string{"5511@s.whatsapp.net"})
	path := got.Avatars["5511@s.whatsapp.net"]
	if path == "" {
		t.Fatal("the fetched picture is not kept")
	}
	drain(a)
	if len(f.asked) != 1 {
		t.Errorf("asked %d times; want once until it is due", len(f.asked))
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Errorf("picture file mode %v; the owner's alone", st.Mode().Perm())
	}
}

// TestAPictureIsAskedAboutAgainWithItsIDAndKeptWhenUnchanged: after three
// days the picture is asked about with the id kept, and WhatsApp's
// "unchanged" keeps the file. If it regresses, a changed photo never shows,
// or an unchanged one is downloaded again.
func TestAPictureIsAskedAboutAgainWithItsIDAndKeptWhenUnchanged(t *testing.T) {
	now := time.Now()
	f := &fakePictures{reply: func(_, known string) (string, []byte, error) {
		if known == "pic1" {
			return known, nil, ErrPictureUnchanged
		}
		return "pic1", aJPEG(t, 96, 96), nil
	}}
	a := newAvatars(t.TempDir(), f)
	a.now = func() time.Time { return now }
	a.get([]string{"g@g.us"})
	drain(a)
	now = now.Add(4 * 24 * time.Hour)
	a.get([]string{"g@g.us"})
	drain(a)
	if len(f.asked) != 2 || f.asked[1] != "g@g.us|pic1" {
		t.Fatalf("asked %v; want the second time with the id kept", f.asked)
	}
	if a.get([]string{"g@g.us"}).Avatars["g@g.us"] == "" {
		t.Error("an unchanged picture was dropped")
	}
}

// TestNoPictureIsRememberedForADay: a chat with none (or one hidden) is not
// asked about on every list, but again a day later. If it regresses, the
// queue spends itself on the same pictureless chats over and over.
func TestNoPictureIsRememberedForADay(t *testing.T) {
	now := time.Now()
	f := &fakePictures{reply: func(string, string) (string, []byte, error) { return "", nil, ErrNoPicture }}
	a := newAvatars(t.TempDir(), f)
	a.now = func() time.Time { return now }
	a.get([]string{"x@s.whatsapp.net"})
	drain(a)
	a.get([]string{"x@s.whatsapp.net"})
	drain(a)
	if len(f.asked) != 1 {
		t.Fatalf("asked %d times within a day", len(f.asked))
	}
	now = now.Add(25 * time.Hour)
	a.get([]string{"x@s.whatsapp.net"})
	drain(a)
	if len(f.asked) != 2 {
		t.Errorf("not asked again after a day")
	}
}

// TestAFailedFetchWritesNothingAndIsDueAgain: offline or a timeout leaves no
// record, so the next list asks again. If it regresses, a chat fetched while
// the connection was down has no picture for days.
func TestAFailedFetchWritesNothingAndIsDueAgain(t *testing.T) {
	f := &fakePictures{reply: func(string, string) (string, []byte, error) { return "", nil, errors.New("not connected") }}
	a := newAvatars(t.TempDir(), f)
	a.get([]string{"y@s.whatsapp.net"})
	drain(a)
	a.get([]string{"y@s.whatsapp.net"})
	drain(a)
	if len(f.asked) != 2 {
		t.Errorf("asked %d times; a failure should leave it due", len(f.asked))
	}
}

// TestTheQueueAsksOneAtATimeWithAPause: the worker never asks two pictures
// back to back. If it regresses, opening the window fires a burst of picture
// queries from the owner's number, which WhatsApp Web never does.
func TestTheQueueAsksOneAtATimeWithAPause(t *testing.T) {
	var times []time.Time
	var mu sync.Mutex
	f := &fakePictures{reply: func(string, string) (string, []byte, error) {
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		return "", nil, ErrNoPicture
	}}
	a := newAvatars(t.TempDir(), f)
	a.pause = 80 * time.Millisecond
	a.get([]string{"a@s.whatsapp.net", "b@s.whatsapp.net", "c@s.whatsapp.net"})
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	a.run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(times) != 3 {
		t.Fatalf("fetched %d of 3", len(times))
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < 70*time.Millisecond {
			t.Errorf("fetch %d came %v after the one before", i, gap)
		}
	}
}

// TestThePictureIsCutToACircle: the kept file is a 96-pixel PNG whose
// corners are transparent and whose centre is the picture. If it regresses,
// the window draws square photos with the background's corners, or none.
func TestThePictureIsCutToACircle(t *testing.T) {
	out, err := circle(aJPEG(t, 160, 100), 96)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 96 || b.Dy() != 96 {
		t.Fatalf("size %v", b)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("the corner is not transparent")
	}
	if r, _, _, a := img.At(20, 48).RGBA(); a == 0 || r < 0x8000 {
		t.Error("the left of the centre square is not the picture's red")
	}
	if _, _, b, a := img.At(76, 48).RGBA(); a == 0 || b < 0x8000 {
		t.Error("the right of the centre square is not the picture's blue")
	}
	if _, err := circle([]byte("not a picture"), 96); err == nil {
		t.Error("garbage became a picture")
	}
}
