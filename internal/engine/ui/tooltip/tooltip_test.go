package tooltip

// These tests are the Red Phase for the new internal/engine/ui/tooltip
// package (story 080). They target the behavior described in SPEC.md
// §Contracts/§Update/§Position Resolve/§Draw and the scenario table in
// SPEC §Red Phase (T-MANUAL-*, T-HOVER-*, T-POS-*, T-DRAW-*, T-SRC-*,
// T-ZERO-1, T-EDGE-*).
//
// State is driven by mutating the package-local fakeSource (mocks_test.go)
// between Update() calls — no ebiten.RunGame, no time.Sleep. Draw targets
// use ebiten.NewImage (headless-safe), mirroring button_test.go.
//
// Tests live in `package tooltip` (white-box, mirrors button asserting the
// private `armed` flag) because SPEC post-conditions reference the private
// owner/content/pinned fields — observable behavior (they gate hover
// stability, lazy content fetch and manual-vs-hover precedence) that the
// public surface intentionally does not expose.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// hoverFixture builds the SPEC T-HOVER-1 fixture: pointer at (50,50), two
// overlapping targets where `high` (added last, highest index = topmost)
// fully covers (45,45,55,55) inside `low` (40,40,60,60).
func hoverFixture() (src *fakeSource, tp *Tooltip, low, high *fakeTarget, lowC, highC *fakeContent) {
	src = newFakeSource(50, 50)
	tp = New(WithSource(src))
	tp.SetSize(image.Pt(3, 3))
	lowC = &fakeContent{}
	highC = &fakeContent{}
	low = &fakeTarget{bounds: image.Rect(40, 40, 60, 60), contentFunc: func() Content { return lowC }}
	high = &fakeTarget{bounds: image.Rect(45, 45, 55, 55), contentFunc: func() Content { return highC }}
	tp.AddTarget(low)
	tp.AddTarget(high)
	return src, tp, low, high, lowC, highC
}

// T-MANUAL-1: Show/Hide toggles Visible [AC-6]
func TestTooltip_ShowHideTogglesVisible(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(10, 10))
	if tp.Visible() {
		t.Fatal("Visible() = true before Show, want false (New must not auto-enable)")
	}

	c := &fakeContent{}
	tp.Show(c)
	if !tp.Visible() {
		t.Fatal("Visible() = false after Show, want true")
	}
	if tp.content != c {
		t.Fatal("content != shown content after Show")
	}

	tp.Hide()
	if tp.Visible() {
		t.Fatal("Visible() = true after Hide, want false")
	}
	if tp.content != nil {
		t.Fatal("content != nil after Hide, want nil")
	}
}

// T-MANUAL-2: Show(nil) frame-only no panic [AC-6, AC-10]
func TestTooltip_ShowNilFrameOnlyNoPanic(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(8, 8))

	tp.Show(nil)
	tp.Update()
	tp.Draw(ebiten.NewImage(16, 16)) // must not panic with nil content

	if !tp.Visible() {
		t.Fatal("Visible() = false after Show(nil), want true")
	}
}

// T-MANUAL-3: pinned skips hover sampling [AC-6, AC-7]
func TestTooltip_PinnedSkipsHoverSampling(t *testing.T) {
	src := newFakeSource(20, 20) // inside tgt bounds below
	tp := New(WithSource(src))
	tp.SetSize(image.Pt(5, 5))

	hoverC := &fakeContent{}
	tgt := &fakeTarget{bounds: image.Rect(15, 15, 25, 25), contentFunc: func() Content { return hoverC }}
	tp.AddTarget(tgt)

	manual := &fakeContent{}
	tp.Show(manual) // pins visibility; manual wins
	tp.Update()     // pointer is over tgt, but hover sampling must be skipped

	if tp.owner != nil {
		t.Fatalf("owner = %v, want nil (pinned must skip hover sampling)", tp.owner)
	}
	if tgt.contentCalls != 0 {
		t.Fatalf("TooltipContent() called %d times, want 0 (hover paused while pinned)", tgt.contentCalls)
	}
	if tp.content != manual {
		t.Fatal("content != manual Show content, want manual content to win")
	}
}

// T-MANUAL-3B: pinned content lifecycle forwarded each tick [AC-9]
func TestTooltip_PinnedContentLifecycleForwardedEachTick(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(10, 10))
	tp.SetMode(PositionFixed)
	tp.SetPosition(image.Pt(0, 0))

	c := &fakeContent{}
	tp.Show(c)
	tp.Update()
	tp.Update()

	if c.setBoundsCalls != 2 {
		t.Fatalf("SetBounds calls = %d, want 2 (one per visible tick)", c.setBoundsCalls)
	}
	if c.updateCalls != 2 {
		t.Fatalf("Update calls = %d, want 2 (one per visible tick)", c.updateCalls)
	}
	if tp.owner != nil {
		t.Fatalf("owner = %v, want nil (hover skipped while pinned)", tp.owner)
	}
}

// T-MANUAL-4: Hide idempotent [AC-6]
func TestTooltip_HideIdempotent(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(4, 4))

	tp.Hide() // hidden already; must stay hidden, no panic
	if tp.Visible() {
		t.Fatal("Visible() = true after Hide on hidden tooltip, want false")
	}
	if tp.content != nil {
		t.Fatal("content != nil after idempotent Hide, want nil")
	}
}

// T-HOVER-1: enter resolves topmost target [AC-7]
func TestTooltip_HoverEnterResolvesTopmostTarget(t *testing.T) {
	_, tp, low, high, _, highC := hoverFixture()

	tp.Update()

	if tp.owner != high {
		t.Fatalf("owner = %v, want high (highest index = topmost)", tp.owner)
	}
	if tp.content != highC {
		t.Fatal("content != high's content after hover enter")
	}
	if !tp.Visible() {
		t.Fatal("Visible() = false after hover enter, want true")
	}
	if low.contentCalls != 0 {
		t.Fatalf("low.TooltipContent() calls = %d, want 0 (low never owned)", low.contentCalls)
	}
	if high.contentCalls != 1 {
		t.Fatalf("high.TooltipContent() calls = %d, want 1 (lazy fetch on enter)", high.contentCalls)
	}
}

// T-HOVER-2: same-owner re-sample no re-fetch [AC-7]
func TestTooltip_SameOwnerResampleNoRefetch(t *testing.T) {
	_, tp, _, high, _, highC := hoverFixture()

	tp.Update() // enter
	tp.Update() // same owner
	tp.Update() // same owner

	if high.contentCalls != 1 {
		t.Fatalf("high.TooltipContent() calls = %d, want 1 (stable re-sample must not re-fetch)", high.contentCalls)
	}
	if tp.content != highC {
		t.Fatal("content changed on same-owner re-sample, want unchanged")
	}
	if !tp.Visible() {
		t.Fatal("Visible() = false on same-owner re-sample, want true")
	}
}

// T-HOVER-3: hover exit hides + clears [AC-7]
func TestTooltip_HoverExitHidesAndClears(t *testing.T) {
	src, tp, _, _, _, _ := hoverFixture()

	tp.Update() // enter → owner == high

	src.setPos(5, 5) // outside all targets
	tp.Update()

	if tp.Visible() {
		t.Fatal("Visible() = true after hover exit, want false")
	}
	if tp.content != nil {
		t.Fatal("content != nil after hover exit, want nil")
	}
	if tp.owner != nil {
		t.Fatalf("owner = %v after hover exit, want nil", tp.owner)
	}
}

// T-HOVER-4: owner swap re-fetches content [AC-7]
func TestTooltip_OwnerSwapRefetchesContent(t *testing.T) {
	src, tp, low, high, lowC, _ := hoverFixture()

	tp.Update() // enter → owner == high

	src.setPos(58, 58) // inside low (40-60), outside high (45-55)
	tp.Update()

	if tp.owner != low {
		t.Fatalf("owner = %v, want low after owner swap", tp.owner)
	}
	if tp.content != lowC {
		t.Fatal("content != low's content after owner swap")
	}
	if high.contentCalls != 1 {
		t.Fatalf("high.TooltipContent() calls = %d, want 1 (not re-fetched after losing ownership)", high.contentCalls)
	}
	if low.contentCalls != 1 {
		t.Fatalf("low.TooltipContent() calls = %d, want 1 (fresh fetch on new owner)", low.contentCalls)
	}
}

// T-HOVER-5: TooltipContent() returns nil → frame-only, owner tracked [AC-7]
func TestTooltip_NilTooltipContentFrameOnlyOwnerTracked(t *testing.T) {
	src := newFakeSource(15, 15)
	tp := New(WithSource(src))
	tp.SetSize(image.Pt(6, 6))

	tgt := &fakeTarget{bounds: image.Rect(10, 10, 30, 30), contentFunc: func() Content { return nil }}
	tp.AddTarget(tgt)

	tp.Update()

	if !tp.Visible() {
		t.Fatal("Visible() = false with nil TooltipContent, want true (frame-only)")
	}
	if tp.content != nil {
		t.Fatal("content != nil, want nil (frame-only)")
	}
	if tp.owner != tgt {
		t.Fatalf("owner = %v, want tgt (owner still tracked for stable re-sample)", tp.owner)
	}

	tp.Draw(ebiten.NewImage(32, 32)) // frame-only draw must not panic

	tp.Update() // same owner, nil content
	if tgt.contentCalls != 1 {
		t.Fatalf("TooltipContent() calls = %d, want 1 (stable re-sample even with nil content)", tgt.contentCalls)
	}
}

// T-HOVER-6: RemoveTarget during ownership hides if no other hit [AC-7]
func TestTooltip_RemoveTargetDuringOwnershipHides(t *testing.T) {
	src := newFakeSource(15, 15)
	tp := New(WithSource(src))
	tp.SetSize(image.Pt(3, 3))

	c := &fakeContent{}
	one := &fakeTarget{bounds: image.Rect(10, 10, 20, 20), contentFunc: func() Content { return c }}
	tp.AddTarget(one)

	tp.Update() // enter → owner == one
	if tp.owner != one {
		t.Fatalf("owner = %v, want one before removal", tp.owner)
	}

	tp.RemoveTarget(one)
	tp.Update() // pointer still at (15,15) but no targets remain

	if tp.Visible() {
		t.Fatal("Visible() = true after removing owner target, want false")
	}
	if tp.owner != nil {
		t.Fatalf("owner = %v, want nil after removal + re-sample", tp.owner)
	}
	if tp.content != nil {
		t.Fatal("content != nil after removal + re-sample, want nil")
	}
}

// T-POS-1: PositionFixed places at SetPosition [AC-8]
func TestTooltip_PositionFixedPlacesAtSetPosition(t *testing.T) {
	tp := New()
	tp.SetMode(PositionFixed)
	tp.SetPosition(image.Pt(100, 200))
	tp.SetSize(image.Pt(10, 10))
	tp.SetStyle(Style{Padding: 2})
	tp.Show(&fakeContent{})

	rect, inner := tp.resolveRect()

	if want := image.Rect(100, 200, 110, 210); rect != want {
		t.Fatalf("rect = %v, want %v", rect, want)
	}
	if want := image.Rect(102, 202, 108, 208); inner != want {
		t.Fatalf("inner = %v, want %v (padding 2 on all sides)", inner, want)
	}
}

// T-POS-2: PositionFollow tracks pointer + offset [AC-8]
func TestTooltip_PositionFollowTracksPointerPlusOffset(t *testing.T) {
	src := newFakeSource(300, 400)
	tp := New(WithSource(src))
	tp.SetMode(PositionFollow)
	tp.SetPosition(image.Pt(5, -10)) // offset from pointer
	tp.SetSize(image.Pt(8, 8))
	tp.Show(&fakeContent{})

	rect, _ := tp.resolveRect()

	if want := image.Rect(305, 390, 313, 398); rect != want {
		t.Fatalf("rect = %v, want %v (pointer + offset)", rect, want)
	}
}

// T-POS-3: padding larger than size → empty inner, frame drawn [AC-8]
func TestTooltip_PaddingLargerThanSizeEmptyInnerFrameDrawn(t *testing.T) {
	tp := New()
	tp.SetMode(PositionFixed)
	tp.SetPosition(image.Pt(0, 0))
	tp.SetSize(image.Pt(6, 6))
	tp.SetStyle(Style{Padding: 5}) // > half of 6 (3) → stdlib Inset yields empty rect

	c := &fakeContent{}
	tp.Show(c)

	_, inner := tp.resolveRect()
	if !inner.Empty() {
		t.Fatalf("inner = %v, want empty (padding exceeds half size)", inner)
	}

	tp.Update()
	if c.setBoundsCalls != 0 || c.updateCalls != 0 {
		t.Fatalf("content lifecycle invoked (setBounds=%d, update=%d), want skipped on empty inner",
			c.setBoundsCalls, c.updateCalls)
	}

	tp.Draw(ebiten.NewImage(16, 16)) // frame drawn, content skipped, no panic
	if c.setBoundsCalls != 0 || c.drawCalls != 0 {
		t.Fatalf("content draw-path invoked (setBounds=%d, draw=%d), want skipped on empty inner",
			c.setBoundsCalls, c.drawCalls)
	}
}

// T-DRAW-1: invisible/nil-dst no-ops [AC-10]
func TestTooltip_DrawInvisibleOrNilDstNoOps(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(4, 4))
	c := &fakeContent{}

	tp.Draw(nil)                   // case A: hidden, nil dst
	tp.Draw(ebiten.NewImage(8, 8)) // case B: hidden, real dst
	tp.Show(c)                     // now visible
	tp.Draw(nil)                   // case C: visible, nil dst
	if c.drawCalls != 0 {
		t.Fatalf("content.Draw calls = %d, want 0 (no draw in any no-op case)", c.drawCalls)
	}
}

// T-DRAW-2: visible content nil no panic [AC-10]
func TestTooltip_DrawVisibleNilContentNoPanic(t *testing.T) {
	tp := New()
	tp.SetSize(image.Pt(4, 4))
	tp.Show(nil)

	tp.Draw(ebiten.NewImage(16, 16)) // frame only, must not panic

	if !tp.Visible() {
		t.Fatal("Visible() = false after Show(nil), want true")
	}
}

// T-SRC-1: WithSource(nil) panics [AC-5]
func TestTooltip_WithSourceNilPanics(t *testing.T) {
	defer func() {
		r := recover()
		if r != "tooltip: WithSource(nil)" {
			t.Fatalf("panic = %v, want %q", r, "tooltip: WithSource(nil)")
		}
	}()
	_ = WithSource(nil)
}

// T-SRC-2: nil source resolves to pointer.Current() [AC-5]
func TestTooltip_NilSourceResolvesToPointerCurrent(t *testing.T) {
	src := newFakeSource(7, 7)
	pointer.SetSource(src)
	defer pointer.RestoreSource()

	tp := New() // no WithSource → must use pointer.Current()
	tp.SetSize(image.Pt(2, 2))

	c := &fakeContent{}
	tgt := &fakeTarget{bounds: image.Rect(0, 0, 10, 10), contentFunc: func() Content { return c }}
	tp.AddTarget(tgt)

	tp.Update()

	if tp.owner != tgt {
		t.Fatalf("owner = %v, want tgt (proves pointer.Current() path used)", tp.owner)
	}
}

// T-ZERO-1: zero-value Tooltip with explicit SetSize usable [AC-5]
func TestTooltip_ZeroValueUsable(t *testing.T) {
	var tp Tooltip
	tp.SetSize(image.Pt(2, 2))
	tp.SetMode(PositionFixed)
	tp.SetPosition(image.Pt(0, 0))

	tp.Show(&fakeContent{})
	tp.Update()
	tp.Draw(ebiten.NewImage(8, 8)) // no panic

	if !tp.Visible() {
		t.Fatal("Visible() = false on zero-value tooltip after Show, want true")
	}
}

// T-EDGE-1: rect half-open — Max edge outside [AC-7]
func TestTooltip_HitTestHalfOpenMaxEdgeOutside(t *testing.T) {
	src := newFakeSource(20, 20) // exactly on Max edge of (10,10,20,20)
	tp := New(WithSource(src))
	tp.SetSize(image.Pt(3, 3))

	tgt := &fakeTarget{bounds: image.Rect(10, 10, 20, 20), contentFunc: func() Content { return &fakeContent{} }}
	tp.AddTarget(tgt)

	tp.Update()

	if tp.owner != nil {
		t.Fatalf("owner = %v, want nil (Max edge excluded, rect half-open)", tp.owner)
	}
	if tp.Visible() {
		t.Fatal("Visible() = true on Max-edge pointer, want false")
	}
}

// T-EDGE-2: Update twice one frame — no double TooltipContent [AC-7]
func TestTooltip_UpdateTwiceOneFrameNoDoubleFetch(t *testing.T) {
	_, tp, _, high, _, _ := hoverFixture()

	tp.Update() // first call resolves owner + content
	tp.Update() // same frame, same owner

	if high.contentCalls != 1 {
		t.Fatalf("high.TooltipContent() calls = %d, want 1 (no double fetch on same-frame re-sample)", high.contentCalls)
	}
}
