package core

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/vt"
)

// Images a pane's program drew with the kitty graphics protocol (chafa,
// timg, kitten icat, an agent showing a chart). The server keeps what was
// sent and where (vt/kitty.go, pane.graphics); the TUI passes it on to the
// terminal it runs in (cmd/tend/graphics.go, herdr's kitty_graphics.rs).
// The window is its own terminal, so it draws them itself: each image is
// written once as a PNG to a folder of the window's, and QML lays it over
// the pane's cells where the placement says. A pane with no images — nearly
// all of them — costs nothing: the snapshot's revision (PaneInfo.Graphics)
// is zero, and nothing is asked.
//
// Where an image goes is the TUI's rule: its row counts from the oldest line
// the pane keeps, and the screen's first row is that history's length, less
// how far back this window is scrolled.

// PaneImage is one image to draw over a pane, in its cells.
type PaneImage struct {
	Src string `json:"src"`
	Col int    `json:"col"`
	Row int    `json:"row"`
	// Cols and Rows are the cells it covers; zero, its own size in pixels
	// (W and H) decides.
	Cols int `json:"cols,omitempty"`
	Rows int `json:"rows,omitempty"`
	W    int `json:"w,omitempty"`
	H    int `json:"h,omitempty"`
	Z    int `json:"z,omitempty"`
}

// paneGraphics is what the window holds of a pane's images.
type paneGraphics struct {
	revision uint64
	result   proto.PaneGraphicsResult
	// files are the images written out, by the pane's image id, and sizes
	// their size in pixels.
	files map[uint32]string
	sizes map[uint32][2]int
	// fetching is a read of the server under way, for revision wanted.
	fetching bool
	wanted   uint64
}

// syncGraphics asks the server for the images of the panes shown whose
// revision moved, off the caller's goroutine.
func (s *Session) syncGraphics() {
	s.mu.Lock()
	c := s.client
	if c == nil || !c.Supports(proto.MethodPaneGraphics) {
		s.mu.Unlock()
		return
	}
	info := map[uint64]uint64{}
	for _, p := range s.snap.Panes {
		info[p.ID] = p.Graphics
	}
	if s.gfx == nil {
		s.gfx = map[uint64]*paneGraphics{}
	}
	shown := map[uint64]bool{}
	var fetch []uint64
	for _, r := range s.shownRectsLocked() {
		shown[r.Pane] = true
		rev := info[r.Pane]
		g := s.gfx[r.Pane]
		if rev == 0 {
			if g != nil {
				g.drop()
				delete(s.gfx, r.Pane)
			}
			continue
		}
		if g == nil {
			g = &paneGraphics{}
			s.gfx[r.Pane] = g
		}
		if g.revision == rev || (g.fetching && g.wanted == rev) {
			continue
		}
		g.fetching, g.wanted = true, rev
		fetch = append(fetch, r.Pane)
	}
	for id, g := range s.gfx {
		if !shown[id] {
			g.drop()
			delete(s.gfx, id)
		}
	}
	s.mu.Unlock()
	for _, pane := range fetch {
		go s.fetchGraphics(c, pane)
	}
}

// fetchGraphics reads a pane's images and writes out the ones not yet
// written.
func (s *Session) fetchGraphics(c interface {
	PaneGraphics(uint64) (proto.PaneGraphicsResult, error)
}, pane uint64) {
	res, err := c.PaneGraphics(pane)
	s.mu.Lock()
	g := s.gfx[pane]
	if g == nil {
		s.mu.Unlock()
		return
	}
	g.fetching = false
	if err != nil {
		s.mu.Unlock()
		return
	}
	dir, old := s.gfxDirLocked(), g.files
	s.mu.Unlock()

	files, sizes := map[uint32]string{}, map[uint32][2]int{}
	for _, img := range res.Images {
		// An image's bytes do not change under its id within a revision;
		// a new revision may have sent new ones, so each is written anew,
		// named by revision, and the old files go.
		path := filepath.Join(dir, fmt.Sprintf("p%d-i%d-r%d.png", pane, img.ID, res.Revision))
		w, h, err := writePNG(path, img)
		if err != nil {
			continue
		}
		files[img.ID], sizes[img.ID] = path, [2]int{w, h}
	}

	s.mu.Lock()
	if g := s.gfx[pane]; g != nil {
		g.result, g.files, g.sizes = res, files, sizes
		g.revision = g.wanted
		if res.Revision > g.revision {
			g.revision = res.Revision
		}
	}
	s.mu.Unlock()
	for id, path := range old {
		if files[id] != path {
			_ = os.Remove(path)
		}
	}
	s.stateChanged()
}

// gfxDirLocked is the window's folder for the images it draws, made on
// first use and removed when the window closes.
func (s *Session) gfxDirLocked() string {
	if s.gfxDir == "" {
		if dir, err := os.MkdirTemp("", "tend-desktop-images-"); err == nil {
			s.gfxDir = dir
		}
	}
	return s.gfxDir
}

// dropGraphicsLocked removes the images written out, as the window closes.
func (s *Session) dropGraphicsLocked() {
	if s.gfxDir != "" {
		_ = os.RemoveAll(s.gfxDir)
	}
	s.gfxDir, s.gfx = "", nil
}

func (g *paneGraphics) drop() {
	for _, path := range g.files {
		_ = os.Remove(path)
	}
}

// writePNG writes an image as a PNG and says its size in pixels: a PNG as
// it came, raw RGB or RGBA made one at the size the program declared.
func writePNG(path string, img proto.GraphicsImage) (int, int, error) {
	switch vt.KittyFormat(img.Format) {
	case vt.KittyPNG:
		cfg, err := png.DecodeConfig(bytes.NewReader(img.Data))
		if err != nil {
			return 0, 0, err
		}
		return cfg.Width, cfg.Height, os.WriteFile(path, img.Data, 0o600)
	case vt.KittyRGB, vt.KittyRGBA:
		step := 3
		if vt.KittyFormat(img.Format) == vt.KittyRGBA {
			step = 4
		}
		w, h := img.Width, img.Height
		if w <= 0 || h <= 0 || len(img.Data) < w*h*step {
			return 0, 0, fmt.Errorf("image %d: %d bytes for %dx%d", img.ID, len(img.Data), w, h)
		}
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < w*h; i++ {
			px := img.Data[i*step:]
			a := uint8(255)
			if step == 4 {
				a = px[3]
			}
			out.SetNRGBA(i%w, i/w, color.NRGBA{px[0], px[1], px[2], a})
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, out); err != nil {
			return 0, 0, err
		}
		return w, h, os.WriteFile(path, buf.Bytes(), 0o600)
	}
	return 0, 0, fmt.Errorf("image %d: format %d", img.ID, img.Format)
}

// paneImagesLocked are the images to draw over a pane now, in its cells.
func (s *Session) paneImagesLocked(pane uint64, rows int) []PaneImage {
	g := s.gfx[pane]
	if g == nil || len(g.result.Placements) == 0 {
		return nil
	}
	top := g.result.History
	if pv := s.panes[pane]; pv != nil && pv.scroll != nil {
		top -= pv.offset
	}
	var out []PaneImage
	for _, p := range g.result.Placements {
		path, ok := g.files[p.ImageID]
		if !ok {
			continue
		}
		y := p.Row - top
		if y < 0 || y >= rows {
			continue // above or below what is drawn
		}
		size := g.sizes[p.ImageID]
		out = append(out, PaneImage{
			Src: "file://" + path, Col: p.Col, Row: y,
			Cols: p.Cols, Rows: p.Rows, W: size[0], H: size[1], Z: p.Z,
		})
	}
	return out
}
