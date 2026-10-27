// Package skin blits manifest-described PNG chrome onto a destination.
//
// It exists so HUD layout code describes *what* to draw ("the fighter panel,
// 96x20, mirrored, tinted") instead of rebuilding shapes pixel by pixel every
// frame. The contract is a manifest JSON file (see scripts/genhud.go for the
// generator and the canonical shape) that pins, per asset:
//
//   - the exact pixel size, so nothing is ever scaled at draw time;
//   - a 9-slice border, so plates stretch without smearing ornament;
//   - optional slots: local rects code draws into (bars, labels, portraits);
//   - optional vertical state rows (a button sheet: normal/hover/disabled).
//
// Conventions:
//   - Integer rects only. A fractional rect is a bug, not a feature: the whole
//     canvas is one tier, so every blit must land on whole pixels.
//   - FilterNearest everywhere. The retro chunk must survive stretching.
//   - A zero Slice means the asset is fixed-size and is blitted 1:1.
//   - Missing assets are negative-cached: Draw returns false once and never
//     touches the disk again. Headless tests run with no assets at all and
//     must degrade to drawing nothing, never to panicking.
//
// Single-threaded: no mutex. Panels are *ebiten.Image, which Ebitengine
// requires to be created on the main goroutine — Draw is the only entry point
// that allocates, and it is always called from the game's draw path.
package skin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// Slice is a 9-slice border in source pixels: Left/Right bound the stretch
// columns, Top/Bottom the stretch rows. Zero on an axis pins that axis 1:1.
//
// MidY/MidH select the "arched" mode instead of the 3x3 grid: the left and
// right columns keep their full height while the middle column occupies only
// rows [MidY, MidY+MidH) of the source. That is how the HUD panels get taller
// at the sides and shorter through the middle. A 3x3 grid cannot express it
// because every column in a row shares one vertical extent.
type Slice struct {
	Left   int `json:"left"`
	Right  int `json:"right"`
	Top    int `json:"top"`
	Bottom int `json:"bottom"`

	MidY int `json:"mid_y,omitempty"`
	MidH int `json:"mid_h,omitempty"`
}

// Arched reports whether the slice uses the arched column mode.
func (s Slice) Arched() bool { return s.MidH > 0 }

// Slot is a local-coordinate rect inside an asset that code draws into. An
// artist may restyle the surrounding plate but must leave slot geometry intact.
type Slot struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Rect converts the slot to a rect anchored at the asset origin.
func (s Slot) Rect() image.Rectangle {
	return image.Rect(s.X, s.Y, s.X+s.W, s.Y+s.H)
}

// Asset is one manifest entry: a PNG plus the metadata needed to blit it.
type Asset struct {
	Name   string          `json:"name"`
	File   string          `json:"file"`
	Width  int             `json:"width"`
	Height int             `json:"height"`
	Slice  Slice           `json:"slice"`
	Slots  map[string]Slot `json:"slots,omitempty"`
	States []int           `json:"states,omitempty"`
}

// Manifest is the on-disk skin description.
type Manifest struct {
	Canvas  [2]int            `json:"canvas"`
	Palette map[string]string `json:"palette,omitempty"`
	Assets  []Asset           `json:"assets"`
}

// Options tunes a single Draw call. The zero value blits the asset 1:1,
// unmirrored and untinted, which is what fixed-size assets (icons, pips) want.
type Options struct {
	// State selects a vertical row of a state sheet (a button). Zero is the
	// first row; ignored for assets without States.
	State int
	// Mirror flips the panel horizontally about its right edge. Used for the
	// enemy side so one asset serves both fighters.
	Mirror bool
	// Tint multiplies the drawn pixels. Used for HP bar fills (green/red) and
	// the armor overlay, so one grey bar asset serves every colour state.
	Tint color.Color
}

// maxCachedPanels bounds the composed-panel cache. The HUD composes a handful
// of rects per layout, so this is a runaway guard, not a tuning knob: if it is
// ever hit, something is drawing an unbounded number of distinct rect sizes.
const maxCachedPanels = 64

// Skin holds the manifest, decoded sources and the composed-panel cache.
type Skin struct {
	fsys    fs.FS
	dir     string
	byName  map[string]*Asset
	ordered []*Asset
	palette map[string]string
	imgs    map[string]*ebiten.Image
	cache   map[string]*ebiten.Image
}

// New loads a manifest and resolves its asset paths relative to dir. A missing
// manifest is an error the caller decides how to surface; missing individual
// PNGs are not — Draw simply reports false for them.
func New(fsys fs.FS, dir, manifestFile string) (*Skin, error) {
	if fsys == nil {
		return nil, fmt.Errorf("skin: nil assets FS")
	}
	data, err := fs.ReadFile(fsys, dir+"/"+manifestFile)
	if err != nil {
		return nil, fmt.Errorf("skin: read manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("skin: parse manifest: %w", err)
	}

	s := &Skin{
		fsys:    fsys,
		dir:     dir,
		byName:  make(map[string]*Asset, len(m.Assets)),
		ordered: make([]*Asset, 0, len(m.Assets)),
		palette: m.Palette,
		imgs:    make(map[string]*ebiten.Image, len(m.Assets)),
		cache:   make(map[string]*ebiten.Image, len(m.Assets)),
	}
	for i := range m.Assets {
		s.byName[m.Assets[i].Name] = &m.Assets[i]
		s.ordered = append(s.ordered, &m.Assets[i])
	}
	return s, nil
}

// Names returns every asset name in manifest order. Callers use it to assert
// a skin is complete without knowing the schema.
func (s *Skin) Names() []string {
	if s == nil {
		return nil
	}
	out := make([]string, 0, len(s.ordered))
	for _, a := range s.ordered {
		out = append(out, a.Name)
	}
	return out
}

// Asset returns the manifest entry for name.
func (s *Skin) Asset(name string) (*Asset, bool) {
	if s == nil {
		return nil, false
	}
	a, ok := s.byName[name]
	return a, ok
}

// Slot returns the named slot rect for an asset, already resolved to absolute
// screen coordinates for a panel drawn at r.
func (s *Skin) Slot(name, slot string, r image.Rectangle) (image.Rectangle, bool) {
	a, ok := s.byName[name]
	if !ok {
		return image.Rectangle{}, false
	}
	sl, ok := a.Slots[slot]
	if !ok {
		return image.Rectangle{}, false
	}
	return sl.Rect().Add(r.Min), true
}

// Color resolves a palette entry ("hp_full", "hp_low", "hp_armor"). Missing
// keys return nil so callers can fall back to their own default.
func (s *Skin) Color(key string) color.Color {
	if s == nil {
		return nil
	}
	return parseHex(s.palette[key])
}

// Draw blits an asset into r. It reports false when the asset or its PNG is
// missing, which is the normal degraded path in headless tests and during a
// partial art pass — never an error the caller must handle.
func (s *Skin) Draw(dst *ebiten.Image, name string, r image.Rectangle, opt Options) bool {
	if s == nil || dst == nil || r.Dx() <= 0 || r.Dy() <= 0 {
		return false
	}
	a, ok := s.byName[name]
	if !ok {
		return false
	}
	img := s.image(a)
	if img == nil {
		return false
	}

	panel := s.panel(a, r.Dx(), r.Dy(), opt.State)
	if panel == nil {
		return false
	}

	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	if opt.Mirror {
		// Order matters: GeoM.Scale multiplies the translation components too,
		// so Scale-then-Translate is the only way to flip about the rect's
		// right edge. Translate-then-Scale moves the panel off-canvas instead
		// (verified with the harness's -probe-mirror mode).
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(r.Max.X), float64(r.Min.Y))
	} else {
		op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	}
	if opt.Tint != nil {
		op.ColorScale.ScaleWithColor(opt.Tint)
	}
	dst.DrawImage(panel, op)
	return true
}

// image decodes an asset's PNG once. A nil result is negative-cached so a
// missing file costs one failed read, not one per frame.
func (s *Skin) image(a *Asset) *ebiten.Image {
	if img, ok := s.imgs[a.Name]; ok {
		return img
	}
	var img *ebiten.Image
	if data, err := fs.ReadFile(s.fsys, s.dir+"/"+a.File); err == nil {
		if decoded, _, err := ebitenutil.NewImageFromReader(bytes.NewReader(data)); err == nil {
			img = decoded
		}
	}
	s.imgs[a.Name] = img
	return img
}

// panel composes (and caches) the 9-sliced asset at the given size and state.
func (s *Skin) panel(a *Asset, w, h, state int) *ebiten.Image {
	key := fmt.Sprintf("%s|%dx%d|%d", a.Name, w, h, state)
	if p, ok := s.cache[key]; ok {
		return p
	}

	src := s.image(a)
	if src == nil {
		s.cache[key] = nil
		return nil
	}

	srcY, srcH := stateRow(a, state)
	if srcH <= 0 || srcY+srcH > src.Bounds().Dy() {
		s.cache[key] = nil
		return nil
	}

	panel := ebiten.NewImage(w, h)
	drawNine(panel, src, a.Slice, srcY, srcH, w, h)

	if len(s.cache) >= maxCachedPanels {
		// Runaway guard: drop everything rather than grow without bound.
		clear(s.cache)
	}
	s.cache[key] = panel
	return panel
}

// stateRow maps a state index onto a source y-offset and row height. Row
// boundaries come from the explicit offsets in the manifest, so sheets with
// uneven rows (a taller disabled plate, say) slice correctly. Assets without
// States are a single row at the top.
func stateRow(a *Asset, state int) (srcY, srcH int) {
	if len(a.States) == 0 {
		return 0, a.Height
	}
	if state < 0 || state >= len(a.States) {
		state = 0
	}
	srcY = a.States[state]
	end := a.Height
	if state+1 < len(a.States) {
		end = a.States[state+1]
	}
	srcH = end - srcY
	if srcH <= 0 {
		// Malformed sheet (offsets out of order or past the image). Returning a
		// zero height makes the caller skip the asset rather than silently draw
		// the wrong row and hide the manifest bug.
		return 0, 0
	}
	return srcY, srcH
}

// cell is one 9-slice sub-rectangle: a source rect and its destination
// position. Cells with a zero dimension are dropped.
type cell struct {
	sx, sy, sw, sh int // source rect, relative to the decoded image
	dx, dy, dw, dh int // destination rect, relative to the panel origin
}

// sliceCells is the pure 9-slice geometry: it maps a (srcW x srcH) source and a
// (w x h) destination onto at most nine cells. Corners and edges keep their
// source size; the middle row and column absorb the difference.
//
// It returns nil when the destination is smaller than the fixed borders (a
// clamped HUD slot), which tells drawNine to fall back to one stretched blit.
// Kept free of Ebitengine types so the arithmetic is unit-testable without a
// graphics backend.
func sliceCells(srcW, srcH int, sl Slice, srcY int, w, h int) []cell {
	if sl.Arched() {
		return archCells(srcW, srcH, sl, srcY, w, h)
	}

	lw, rw, th, bh := sl.Left, sl.Right, sl.Top, sl.Bottom
	mw, mh := srcW-lw-rw, srcH-th-bh
	dw, dh := w-lw-rw, h-th-bh

	if mw <= 0 || mh <= 0 || dw < 0 || dh < 0 {
		return nil
	}

	// rows/cols are {srcOffset, dstOffset, srcSize, dstSize}. Source and
	// destination sizes MUST stay separate: using the destination width as the
	// source width clamps the sub-rect at the asset edge, so the middle cell
	// never actually stretches.
	rows := [3][4]int{
		{srcY, 0, th, th},
		{srcY + th, th, mh, dh},
		{srcY + th + mh, th + dh, bh, bh},
	}
	cols := [3][4]int{
		{0, 0, lw, lw},
		{lw, lw, mw, dw},
		{lw + mw, lw + dw, rw, rw},
	}

	cells := make([]cell, 0, 9)
	for _, row := range rows {
		if row[2] <= 0 || row[3] <= 0 {
			continue
		}
		for _, col := range cols {
			if col[2] <= 0 || col[3] <= 0 {
				continue
			}
			cells = append(cells, cell{
				sx: col[0], sy: row[0], sw: col[2], sh: row[2],
				dx: col[1], dy: row[1], dw: col[3], dh: row[3],
			})
		}
	}
	return cells
}

// archCells is the arched column mode: the side columns keep the full source
// height while the middle column occupies only rows [MidY, MidY+MidH) of the
// source. Only the horizontal axis stretches, which is what keeps the
// silhouette intact when the panel is widened.
func archCells(srcW, srcH int, sl Slice, srcY int, w, h int) []cell {
	lw, rw := sl.Left, sl.Right
	if lw+rw >= w || sl.MidY+sl.MidH > srcH || sl.MidY < 0 {
		return nil
	}
	return []cell{
		{sx: 0, sy: srcY, sw: lw, sh: srcH, dx: 0, dy: 0, dw: lw, dh: h},
		{
			sx: lw, sy: srcY + sl.MidY, sw: srcW - lw - rw, sh: sl.MidH,
			dx: lw, dy: sl.MidY, dw: w - lw - rw, dh: sl.MidH,
		},
		{sx: srcW - rw, sy: srcY, sw: rw, sh: srcH, dx: w - rw, dy: 0, dw: rw, dh: h},
	}
}

// drawNine blits src into dst as a 9-slice using sliceCells' geometry. A
// degenerate rect (destination smaller than the fixed borders) falls back to a
// single stretched blit so the caller never has to special-case a clamped
// HUD slot.
func drawNine(dst, src *ebiten.Image, sl Slice, srcY, srcH, w, h int) {
	sw := src.Bounds().Dx()

	cells := sliceCells(sw, srcH, sl, srcY, w, h)
	if cells == nil {
		row := src.SubImage(image.Rect(0, srcY, sw, srcY+srcH)).(*ebiten.Image)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
		op.GeoM.Scale(float64(w)/float64(sw), float64(h)/float64(srcH))
		dst.DrawImage(row, op)
		return
	}

	for _, c := range cells {
		sub := src.SubImage(image.Rect(c.sx, c.sy, c.sx+c.sw, c.sy+c.sh)).(*ebiten.Image)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
		op.GeoM.Scale(float64(c.dw)/float64(c.sw), float64(c.dh)/float64(c.sh))
		op.GeoM.Translate(float64(c.dx), float64(c.dy))
		dst.DrawImage(sub, op)
	}
}

// parseHex reads "#RRGGBB" / "#RGB". Anything else (including "") yields nil,
// which the callers already treat as "use the caller's default colour".
func parseHex(s string) color.Color {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return nil
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return nil
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}
