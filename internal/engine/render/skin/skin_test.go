package skin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"
)

// solidPNG encodes a w x h image of one colour so Draw tests exercise the real
// decoder instead of a stub.
func solidPNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// manifestJSON is a minimal manifest: one 24x24 9-sliced plate, one 8x8 fixed
// icon and one 28x60 three-state button sheet.
func manifestJSON(t *testing.T) []byte {
	t.Helper()
	return []byte(`{
	  "canvas": [320, 180],
	  "palette": {"hp_full": "#4ADE80", "hp_low": "#EF4444"},
	  "assets": [
	    {"name":"plate","file":"plate.png","width":24,"height":24,
	     "slice":{"left":4,"right":4,"top":4,"bottom":4},
	     "slots":{"bar":{"x":3,"y":10,"w":18,"h":4}}},
	    {"name":"icon","file":"icon.png","width":8,"height":8},
	    {"name":"btn","file":"btn.png","width":28,"height":60,
	     "slice":{"left":4,"right":4,"top":4,"bottom":4},
	     "states":[0,20,40]}
	  ]
	}`)
}

func testFS(t *testing.T, manifest []byte, files map[string][]byte) fs.FS {
	t.Helper()
	m := fstest.MapFS{
		"hud/manifest.json": &fstest.MapFile{Data: manifest},
	}
	for name, data := range files {
		m["hud/"+name] = &fstest.MapFile{Data: data}
	}
	return m
}

// fullFS is the happy-path fixture: every manifest asset has its PNG.
func fullFS(t *testing.T) fs.FS {
	return testFS(t, manifestJSON(t), map[string][]byte{
		"plate.png": solidPNG(t, 24, 24, color.White),
		"icon.png":  solidPNG(t, 8, 8, color.White),
		"btn.png":   solidPNG(t, 28, 60, color.White),
	})
}

func newTestSkin(t *testing.T) *Skin {
	t.Helper()
	s, err := New(fullFS(t), "hud", "manifest.json")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestNew_ReadsManifest(t *testing.T) {
	s := newTestSkin(t)

	got := s.Names()
	want := []string{"plate", "icon", "btn"}
	if len(got) != len(want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Names()[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	a, ok := s.Asset("plate")
	if !ok {
		t.Fatal("expected plate asset")
	}
	if a.Width != 24 || a.Slice.Left != 4 {
		t.Errorf("plate entry = %+v, want 24 wide with a 4px slice", a)
	}
}

func TestNew_NilFSAndMissingManifest(t *testing.T) {
	if _, err := New(nil, "hud", "manifest.json"); err == nil {
		t.Error("expected error for a nil assets FS")
	}
	if _, err := New(fstest.MapFS{}, "hud", "manifest.json"); err == nil {
		t.Error("expected error for a missing manifest")
	}
}

func TestNew_MalformedManifest(t *testing.T) {
	fsys := testFS(t, []byte(`{"assets": [`), nil)
	if _, err := New(fsys, "hud", "manifest.json"); err == nil {
		t.Error("expected a parse error, got nil")
	}
}

// Draw must report false (not panic, not error) for an unknown asset name, so a
// half-finished art pass degrades instead of taking the frame down.
func TestDraw_UnknownAssetReportsFalse(t *testing.T) {
	s := newTestSkin(t)
	dst := ebiten.NewImage(40, 40)
	if s.Draw(dst, "nope", image.Rect(0, 0, 20, 20), Options{}) {
		t.Error("expected false for an unknown asset name")
	}
}

// A manifest entry whose PNG was never drawn must not panic and must be
// negative-cached: the second call must not even attempt a re-read.
func TestDraw_MissingPNGIsNegativeCached(t *testing.T) {
	fsys := testFS(t, manifestJSON(t), map[string][]byte{"plate.png": solidPNG(t, 24, 24, color.White)})
	s, err := New(fsys, "hud", "manifest.json")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	dst := ebiten.NewImage(40, 40)

	if s.Draw(dst, "icon", image.Rect(0, 0, 8, 8), Options{}) {
		t.Error("expected false for an asset with no PNG")
	}
	if s.imgs["icon"] != nil {
		t.Error("expected the miss to be cached as nil")
	}
	if got, ok := s.imgs["icon"]; !ok || got != nil {
		t.Error("expected a cached nil entry for the missing icon")
	}
	if s.Draw(dst, "icon", image.Rect(0, 0, 8, 8), Options{}) {
		t.Error("expected false again from the cached miss")
	}
}

func TestDraw_ComposesAndCachesPanels(t *testing.T) {
	s := newTestSkin(t)
	dst := ebiten.NewImage(80, 80)
	r := image.Rect(0, 0, 40, 30)

	if !s.Draw(dst, "plate", r, Options{}) {
		t.Fatal("expected the plate to draw")
	}
	key := "plate|40x30|0"
	first, ok := s.cache[key]
	if !ok || first == nil {
		t.Fatalf("expected a cached panel under %q", key)
	}

	if !s.Draw(dst, "plate", r, Options{}) {
		t.Fatal("expected the second draw to succeed")
	}
	if s.cache[key] != first {
		t.Error("expected the composed panel to be reused, not rebuilt")
	}
	if b := first.Bounds(); b.Dx() != 40 || b.Dy() != 30 {
		t.Errorf("cached panel = %dx%d, want 40x30", b.Dx(), b.Dy())
	}
}

// Different rect sizes and different states are different cache entries: a
// stretched panel must never be served for a smaller rect.
func TestDraw_CacheKeyIncludesSizeAndState(t *testing.T) {
	s := newTestSkin(t)
	dst := ebiten.NewImage(80, 80)

	s.Draw(dst, "plate", image.Rect(0, 0, 40, 30), Options{})
	s.Draw(dst, "plate", image.Rect(0, 0, 60, 30), Options{})
	s.Draw(dst, "btn", image.Rect(0, 0, 28, 20), Options{State: 0})
	s.Draw(dst, "btn", image.Rect(0, 0, 28, 20), Options{State: 1})

	for _, key := range []string{"plate|40x30|0", "plate|60x30|0", "btn|28x20|0", "btn|28x20|1"} {
		if _, ok := s.cache[key]; !ok {
			t.Errorf("missing cache entry %q", key)
		}
	}
	if s.cache["plate|40x30|0"] == s.cache["plate|60x30|0"] {
		t.Error("panels of different sizes must not share a cache entry")
	}
	if s.cache["btn|28x20|0"] == s.cache["btn|28x20|1"] {
		t.Error("different button states must not share a cache entry")
	}
}

// stateRow must clamp an out-of-range state rather than read past the sheet.
func TestStateRow_ClampsOutOfRange(t *testing.T) {
	tests := []struct {
		name       string
		height     int
		states     []int
		state      int
		wantY      int
		wantHeight int
	}{
		{"no sheet uses the whole asset", 24, nil, 0, 0, 24},
		{"first row", 60, []int{0, 20, 40}, 0, 0, 20},
		{"middle row", 60, []int{0, 20, 40}, 1, 20, 20},
		{"last row", 60, []int{0, 20, 40}, 2, 40, 20},
		{"negative clamps to first", 60, []int{0, 20, 40}, -3, 0, 20},
		{"past the end clamps to first", 60, []int{0, 20, 40}, 9, 0, 20},
		// Uneven rows must come from the offsets, not Height/len(States).
		{"uneven rows", 70, []int{0, 20, 50}, 1, 20, 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Asset{Height: tt.height, States: tt.states}
			gotY, gotH := stateRow(a, tt.state)
			if gotY != tt.wantY || gotH != tt.wantHeight {
				t.Errorf("stateRow(%d) = (%d, %d), want (%d, %d)", tt.state, gotY, gotH, tt.wantY, tt.wantHeight)
			}
		})
	}
}

// A sheet row that runs past the decoded image must be rejected rather than
// sampled out of bounds.
func TestStateRow_RowBeyondImageIsRejected(t *testing.T) {
	s := newTestSkin(t)
	// Force a bad sheet: the manifest says the rows are 20px but ask for a
	// state whose offset lands past the 60px image once shifted.
	a := &Asset{Name: "btn", File: "btn.png", Width: 28, Height: 60, States: []int{0, 20, 999}}
	if panel := s.panel(a, 28, 20, 2); panel != nil {
		t.Error("expected a row offset past the image to be rejected")
	}
}

func TestSlot_ResolvesToAbsoluteRect(t *testing.T) {
	s := newTestSkin(t)

	got, ok := s.Slot("plate", "bar", image.Rect(10, 20, 40, 50))
	if !ok {
		t.Fatal("expected the bar slot to resolve")
	}
	want := image.Rect(13, 30, 31, 34)
	if got != want {
		t.Errorf("Slot bar = %v, want %v", got, want)
	}

	if _, ok := s.Slot("plate", "nope", image.Rect(0, 0, 10, 10)); ok {
		t.Error("expected false for an unknown slot")
	}
	if _, ok := s.Slot("nope", "bar", image.Rect(0, 0, 10, 10)); ok {
		t.Error("expected false for an unknown asset")
	}
}

func TestColor_ParsesHex(t *testing.T) {
	s := newTestSkin(t)

	tests := []struct {
		name    string
		key     string
		want    color.Color
		wantNil bool
	}{
		{"six digit", "hp_full", color.NRGBA{R: 0x4a, G: 0xde, B: 0x80, A: 0xff}, false},
		{"second entry", "hp_low", color.NRGBA{R: 0xef, G: 0x44, B: 0x44, A: 0xff}, false},
		{"missing key", "nope", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.Color(tt.key)
			if tt.wantNil {
				if got != nil {
					t.Errorf("Color(%q) = %v, want nil", tt.key, got)
				}
				return
			}
			if got != tt.want {
				t.Errorf("Color(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestParseHex_Direct(t *testing.T) {
	tests := []struct {
		in   string
		want color.Color
	}{
		{"#FFFFFF", color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}},
		{"ffffff", color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}},
		{"#f00", color.NRGBA{R: 0xff, G: 0, B: 0, A: 0xff}},
		{"  #101010 ", color.NRGBA{R: 0x10, G: 0x10, B: 0x10, A: 0xff}},
		{"", nil},
		{"#12345", nil},
		{"nothex", nil},
	}
	for _, tt := range tests {
		got := parseHex(tt.in)
		if tt.want == nil {
			if got != nil {
				t.Errorf("parseHex(%q) = %v, want nil", tt.in, got)
			}
			continue
		}
		if got != tt.want {
			t.Errorf("parseHex(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// sliceCells is the testable seam: pure integer arithmetic, no Ebitengine
// types. These cases pin the whole 9-slice contract — corners and edges keep
// their source size, the middle absorbs the difference, and the cells tile the
// destination exactly once.
func TestSliceCells_CornersFixedMiddleStretched(t *testing.T) {
	const srcW, srcH = 24, 24
	sl := Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}
	const dstW, dstH = 60, 30

	cells := sliceCells(srcW, srcH, sl, 0, dstW, dstH)
	if len(cells) != 9 {
		t.Fatalf("got %d cells, want 9", len(cells))
	}

	byPos := map[[2]int]cell{}
	for _, c := range cells {
		byPos[[2]int{c.dx, c.dy}] = c
	}

	tests := []struct {
		name               string
		dx, dy             int
		wantSrcW, wantSrcH int
		wantDstW, wantDstH int
	}{
		{"top-left corner is untouched", 0, 0, 4, 4, 4, 4},
		{"top-right corner is untouched", dstW - 4, 0, 4, 4, 4, 4},
		{"bottom-left corner is untouched", 0, dstH - 4, 4, 4, 4, 4},
		{"bottom-right corner is untouched", dstW - 4, dstH - 4, 4, 4, 4, 4},
		{"top edge stretches horizontally", 4, 0, 16, 4, dstW - 8, 4},
		{"bottom edge stretches horizontally", 4, dstH - 4, 16, 4, dstW - 8, 4},
		{"left edge stretches vertically", 0, 4, 4, 16, 4, dstH - 8},
		{"right edge stretches vertically", dstW - 4, 4, 4, 16, 4, dstH - 8},
		{"centre absorbs both axes", 4, 4, 16, 16, dstW - 8, dstH - 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ok := byPos[[2]int{tt.dx, tt.dy}]
			if !ok {
				t.Fatalf("no cell at (%d,%d)", tt.dx, tt.dy)
			}
			if c.sw != tt.wantSrcW || c.sh != tt.wantSrcH {
				t.Errorf("source size = %dx%d, want %dx%d", c.sw, c.sh, tt.wantSrcW, tt.wantSrcH)
			}
			if c.dw != tt.wantDstW || c.dh != tt.wantDstH {
				t.Errorf("destination size = %dx%d, want %dx%d", c.dw, c.dh, tt.wantDstW, tt.wantDstH)
			}
		})
	}
}

// Regression: the middle cell's SOURCE rect must come from the source width, not
// the destination width. Conflating them clamps the sub-rect at the asset edge,
// so a stretched bar silently renders as a 1:1 blit of its leftmost columns
// with a transparent gap for the rest.
func TestSliceCells_MiddleSourceIsBoundedByTheAsset(t *testing.T) {
	const srcW, srcH = 24, 8
	sl := Slice{Left: 4, Right: 4, Top: 3, Bottom: 3}

	for _, dstW := range []int{24, 39, 46, 84, 200} {
		cells := sliceCells(srcW, srcH, sl, 0, dstW, srcH)
		if cells == nil {
			t.Fatalf("dstW=%d: expected cells", dstW)
		}
		for _, c := range cells {
			if c.sx+c.sw > srcW {
				t.Errorf("dstW=%d: source rect %d..%d escapes the %dpx asset",
					dstW, c.sx, c.sx+c.sw, srcW)
			}
			if c.dx+c.dw > dstW {
				t.Errorf("dstW=%d: destination rect %d..%d escapes it",
					dstW, c.dx, c.dx+c.dw)
			}
		}
	}
}

// The nine cells must tile the destination with no gap and no overlap: the
// union of destination rects has to cover every pixel exactly once.
func TestSliceCells_TileDestinationExactlyOnce(t *testing.T) {
	const srcW, srcH = 24, 24
	sl := Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}
	const dstW, dstH = 41, 23

	cells := sliceCells(srcW, srcH, sl, 0, dstW, dstH)
	cover := make([]int, dstW*dstH)
	for _, c := range cells {
		for y := c.dy; y < c.dy+c.dh; y++ {
			for x := c.dx; x < c.dx+c.dw; x++ {
				if x < 0 || y < 0 || x >= dstW || y >= dstH {
					t.Fatalf("cell escapes the destination at (%d,%d) size %dx%d", c.dx, c.dy, c.dw, c.dh)
				}
				cover[y*dstW+x]++
			}
		}
	}
	for i, n := range cover {
		if n != 1 {
			x, y := i%dstW, i/dstW
			t.Fatalf("pixel (%d,%d) covered %d times, want exactly 1", x, y, n)
		}
	}
}

// A state sheet must offset every row's source y by the state's srcY while
// leaving the destination offsets identical.
func TestSliceCells_StateSheetOffsetsSourceOnly(t *testing.T) {
	const srcW, srcH, rowH = 28, 60, 20
	sl := Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}

	for state, srcY := range map[int]int{0: 0, 1: 20, 2: 40} {
		cells := sliceCells(srcW, rowH, sl, srcY, 28, rowH)
		if len(cells) != 9 {
			t.Fatalf("state %d: got %d cells, want 9", state, len(cells))
		}
		for _, c := range cells {
			if c.sy < srcY || c.sy+c.sh > srcY+rowH {
				t.Errorf("state %d: source row %d..%d escapes its sheet row %d..%d", state, c.sy, c.sy+c.sh, srcY, srcY+rowH)
			}
		}
	}
}

// Zero borders mean a fixed-size asset drawn into a rect of the same size: one
// cell covering the whole source, no decomposition. Regression guard for the
// switch-on-source-offset bug, which dropped zero-bordered assets entirely.
func TestSliceCells_ZeroBordersYieldSingleCell(t *testing.T) {
	cells := sliceCells(8, 8, Slice{}, 0, 8, 8)
	if len(cells) != 1 {
		t.Fatalf("got %d cells, want 1 for a fixed-size asset", len(cells))
	}
	c := cells[0]
	if c.sx != 0 || c.sy != 0 || c.sw != 8 || c.sh != 8 || c.dx != 0 || c.dy != 0 || c.dw != 8 || c.dh != 8 {
		t.Errorf("cell = %+v, want the full 8x8 source at the origin", c)
	}
}

// Arched mode: the side columns keep the full height while the middle occupies
// only rows [MidY, MidY+MidH). That is the "taller at the edges, narrower in the
// middle" silhouette the HUD panels use.
func TestSliceCells_ArchedKeepsTallSidesAndShortMiddle(t *testing.T) {
	const srcW, srcH = 128, 28
	sl := Slice{Left: 8, Right: 8, MidY: 5, MidH: 18}

	cells := sliceCells(srcW, srcH, sl, 0, 128, srcH)
	if len(cells) != 3 {
		t.Fatalf("got %d cells, want 3 (left cap, middle, right cap)", len(cells))
	}

	left, middle, right := cells[0], cells[1], cells[2]

	if left.sh != srcH || left.dh != srcH {
		t.Errorf("left cap height = src %d / dst %d, want the full %d", left.sh, left.dh, srcH)
	}
	if right.sh != srcH || right.dh != srcH {
		t.Errorf("right cap height = src %d / dst %d, want the full %d", right.sh, right.dh, srcH)
	}
	if middle.sh != 18 || middle.dh != 18 {
		t.Errorf("middle height = src %d / dst %d, want 18", middle.sh, middle.dh)
	}
	if middle.sy != 5 || middle.dy != 5 {
		t.Errorf("middle offset = src %d / dst %d, want 5", middle.sy, middle.dy)
	}
	if left.dx != 0 || middle.dx != 8 || right.dx != 120 {
		t.Errorf("column x offsets = %d, %d, %d; want 0, 8, 120", left.dx, middle.dx, right.dx)
	}
	// The side caps must not reach into the middle's columns, or widening the
	// panel would drag the tall ends inward.
	if left.sx+left.sw > 8 || middle.sx != 8 {
		t.Errorf("left cap ends at %d, middle starts at %d; want 8 and 8", left.sx+left.sw, middle.sx)
	}
}

// Arched mode stretches only horizontally: the silhouette must survive a wider
// destination panel, which is the whole point of the mode.
func TestSliceCells_ArchedStretchesWidthOnly(t *testing.T) {
	const srcW, srcH = 128, 28
	sl := Slice{Left: 8, Right: 8, MidY: 5, MidH: 18}

	for _, dstW := range []int{128, 160, 200} {
		cells := sliceCells(srcW, srcH, sl, 0, dstW, srcH)
		if len(cells) != 3 {
			t.Fatalf("dstW=%d: got %d cells, want 3", dstW, len(cells))
		}
		middle := cells[1]
		if middle.dw != dstW-16 {
			t.Errorf("dstW=%d: middle destination width = %d, want %d", dstW, middle.dw, dstW-16)
		}
		if middle.dh != 18 || middle.dy != 5 {
			t.Errorf("dstW=%d: middle vertical geometry changed (dy=%d dh=%d)", dstW, middle.dy, middle.dh)
		}
		for _, c := range cells {
			if c.sx+c.sw > srcW {
				t.Errorf("dstW=%d: source rect escapes the asset", dstW)
			}
			if c.dx+c.dw > dstW {
				t.Errorf("dstW=%d: destination rect %d..%d escapes the panel", dstW, c.dx, c.dx+c.dw)
			}
		}
	}
}

func TestSliceCells_ArchedRejectsDegenerateRects(t *testing.T) {
	tests := []struct {
		name       string
		srcW, srcH int
		sl         Slice
		w          int
	}{
		{"destination narrower than the caps", 128, 28, Slice{Left: 8, Right: 8, MidY: 5, MidH: 18}, 12},
		{"middle band past the source", 128, 28, Slice{Left: 8, Right: 8, MidY: 20, MidH: 30}, 160},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sliceCells(tt.srcW, tt.srcH, tt.sl, 0, tt.w, tt.srcH); got != nil {
				t.Errorf("got %d cells, want nil so drawNine falls back", len(got))
			}
		})
	}
}

func TestSliceCells_DegenerateReturnsNil(t *testing.T) {
	tests := []struct {
		name       string
		srcW, srcH int
		sl         Slice
		w, h       int
	}{
		{"destination narrower than the borders", 24, 24, Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}, 6, 10},
		{"destination shorter than the borders", 24, 24, Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}, 10, 6},
		{"borders exceed the source", 8, 8, Slice{Left: 5, Right: 5, Top: 5, Bottom: 5}, 20, 20},
		{"borders exactly consume the source", 8, 8, Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}, 20, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sliceCells(tt.srcW, tt.srcH, tt.sl, 0, tt.w, tt.h); got != nil {
				t.Errorf("got %d cells, want nil so drawNine falls back", len(got))
			}
		})
	}
}

// drawNine must not panic on the degenerate path: a destination smaller than
// the fixed borders falls back to one stretched blit.
func TestDrawNine_DegenerateRectDoesNotPanic(t *testing.T) {
	src := ebiten.NewImage(24, 24)
	dst := ebiten.NewImage(4, 4)
	drawNine(dst, src, Slice{Left: 4, Right: 4, Top: 4, Bottom: 4}, 0, 24, 4, 4)
}

// The cache is a runaway guard, not a tuning knob: exceeding it clears rather
// than growing without bound.
func TestPanel_CacheIsBounded(t *testing.T) {
	s := newTestSkin(t)
	dst := ebiten.NewImage(4, 4)
	for i := range maxCachedPanels + 5 {
		s.Draw(dst, "plate", image.Rect(0, 0, i+1, 4), Options{})
	}
	if len(s.cache) > maxCachedPanels {
		t.Errorf("cache grew to %d entries, want <= %d", len(s.cache), maxCachedPanels)
	}
}

// A nil Skin must be safe to call: scenes hold one that may never load.
func TestDraw_NilSkinIsSafe(t *testing.T) {
	var s *Skin
	dst := ebiten.NewImage(8, 8)
	if s.Draw(dst, "plate", image.Rect(0, 0, 8, 8), Options{}) {
		t.Error("expected false from a nil skin")
	}
	if got := s.Names(); len(got) != 0 {
		t.Errorf("Names() on nil skin = %v, want empty", got)
	}
	if _, ok := s.Asset("plate"); ok {
		t.Error("expected no asset from a nil skin")
	}
	if s.Color("hp_full") != nil {
		t.Error("expected nil colour from a nil skin")
	}
}

// Mirror must still land the panel inside the requested rect: the flip happens
// about the rect's right edge, not the screen's.
func TestDraw_MirroredPanelOccupiesRequestedRect(t *testing.T) {
	s := newTestSkin(t)
	dst := ebiten.NewImage(80, 40)
	r := image.Rect(30, 5, 70, 25)

	if !s.Draw(dst, "plate", r, Options{Mirror: true}) {
		t.Fatal("expected the mirrored draw to succeed")
	}
	if b := s.cache["plate|40x20|0"].Bounds(); b.Dx() != 40 || b.Dy() != 20 {
		t.Errorf("mirrored panel = %dx%d, want 40x20", b.Dx(), b.Dy())
	}
}
