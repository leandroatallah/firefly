package labeledbutton

// These tests are the Red Phase for the new internal/engine/ui/labeledbutton
// package (story 079). They target the behavior described in SPEC.md §1-§7
// and the post-conditions enumerated in the §7.2 triple table (T-01..T-13).
//
// The underlying *button.Button state machine is driven by mutating the
// package-local fakeSource (mocks_test.go) between promoted Update() calls
// — no ebiten.RunGame, no time.Sleep.
//
// Tests live in `package labeledbutton` so they can assert the unexported
// helpers insetRect and textOpForRect exactly as SPEC §7.2 (T-10..T-13)
// requires; the helpers are observable through the public Draw behavior
// (centered text translation / size clamping) but are also unit-tested
// directly per the SPEC triples.
//
// T-09 (SPEC §5) verifies the GeoM reading convention against the installed
// ebiten/v2.GeoM API: Element(0,2)=tx, Element(1,2)=ty
// (geom.go: Element(i,j), rows 0-1, cols 0-2).

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/button"
)

// newLabeled builds a LabeledButton backed by a fresh *button.Button with the
// fakeSource injected, the real tiny5 font loaded via realFont, and the
// given text/size. Centralizes the T-01..T-09 fixture so each scenario reads
// as the SPEC triple (pre/act/post) without boilerplate.
func newLabeled(t *testing.T, src *fakeSource, text string, size float64) *LabeledButton {
	t.Helper()
	return New(button.New(button.WithSource(src)), realFont(t), text, size)
}

// mustState fatals with both names when the promoted state does not match.
func mustState(t *testing.T, lb *LabeledButton, want button.State) {
	t.Helper()
	if got := lb.State(); got != want {
		t.Fatalf("State() = %v, want %v", got, want)
	}
}

// assertNoPanic wraps an act that must not panic, fataling with the recovered
// value otherwise. Mirrors the "no panic" post-condition throughout SPEC §7.2.
func assertNoPanic(t *testing.T, label string, act func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", label, r)
		}
	}()
	act()
}

// approx reports whether two floats agree within a small tolerance; GeoM
// translation values are computed from int math, so any nonzero divergence
// is a real bug. SPEC §5 calls for "small float tolerance".
func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// T-01: New wires fields [AC-6]
//
// New must install the caller-owned *button.Button, the font, the text and
// the size verbatim, and leave TextColor nil (font default applies).
func TestLabeledButton_NewWiresFields(t *testing.T) {
	src := newFakeSource(5, 5)
	b := button.New(button.WithSource(src))
	f := realFont(t)

	lb := New(b, f, "End Turn", 12)

	if lb.Button != b {
		t.Fatalf("Button = %p, want %p (caller-owned, no defensive copy)", lb.Button, b)
	}
	if lb.Font != f {
		t.Fatal("Font not wired by New")
	}
	if lb.Text != "End Turn" {
		t.Fatalf("Text = %q, want %q", lb.Text, "End Turn")
	}
	if lb.FontSize != 12 {
		t.Fatalf("FontSize = %v, want 12", lb.FontSize)
	}
	if lb.TextColor != nil {
		t.Fatalf("TextColor = %v, want nil (font default applies)", lb.TextColor)
	}
}

// T-02: promoted accessors callable [AC-3]
//
// Pointer-embedding *button.Button must promote every accessor the SPEC
// enumerates (Update/State/Bounds/SetBounds/SetOnClick/SetStyle/SetEnabled/
// Enabled/Source). Calling them on a *LabeledButton compiles AND behaves
// exactly as on the embedded *button.Button.
func TestLabeledButton_PromotedAccessors(t *testing.T) {
	src := newFakeSource(5, 5)
	lb := newLabeled(t, src, "End Turn", 12)

	lb.SetBounds(image.Rect(10, 10, 60, 30))
	n := 0
	lb.SetOnClick(func() { n++ })

	lb.SetStyle(button.Style{Padding: 4})
	lb.SetEnabled(false)
	lb.SetEnabled(true)

	if got := lb.Bounds(); got != image.Rect(10, 10, 60, 30) {
		t.Fatalf("Bounds() = %v, want Rect(10,10,60,30)", got)
	}
	if !lb.Enabled() {
		t.Fatal("Enabled() = false, want true after SetEnabled(true)")
	}
	mustState(t, lb, button.StateIdle)
	if lb.Source() != pointer.Source(src) {
		t.Fatalf("Source() = %v, want the injected fake", lb.Source())
	}
}

// T-03: click cycle via promoted Update [AC-6]
//
// The click cycle (Idle → Hover → Pressed → click+Hover) must work through
// the promoted Update/State/OnClick exactly as on a raw *button.Button,
// proving LabeledButton adds behavior to Draw only (SPEC §3).
func TestLabeledButton_ClickCycleViaPromotedUpdate(t *testing.T) {
	src := newFakeSource(5, 5) // outside bounds
	lb := newLabeled(t, src, "End Turn", 12)
	lb.SetBounds(image.Rect(10, 10, 60, 30))
	n := 0
	lb.SetOnClick(func() { n++ })

	lb.Update()
	mustState(t, lb, button.StateIdle)

	src.setPos(20, 20)
	lb.Update()
	mustState(t, lb, button.StateHover)

	src.press(pointer.ButtonPrimary)
	lb.Update()
	mustState(t, lb, button.StatePressed)
	if n != 0 {
		t.Fatalf("clicks = %d, want 0 (press must not fire)", n)
	}

	src.release(pointer.ButtonPrimary)
	lb.Update()
	if n != 1 {
		t.Fatalf("clicks = %d, want 1 (release-inside-armed fires once)", n)
	}
	mustState(t, lb, button.StateHover)
}

// T-04: Draw smoke across four states [AC-6]
//
// Draw must render the embedded Button plus the centered text without panic
// for every button state reachable through the public API.
func TestLabeledButton_DrawAcrossStates(t *testing.T) {
	src := newFakeSource(5, 5) // outside bounds
	lb := newLabeled(t, src, "X", 10)
	lb.SetBounds(image.Rect(0, 0, 80, 40))
	dst := ebiten.NewImage(80, 40)

	// Idle
	assertNoPanic(t, "Draw Idle", func() { lb.Draw(dst) })
	mustState(t, lb, button.StateIdle)

	// Hover
	src.setPos(40, 20)
	lb.Update()
	mustState(t, lb, button.StateHover)
	assertNoPanic(t, "Draw Hover", func() { lb.Draw(dst) })

	// Pressed
	src.press(pointer.ButtonPrimary)
	lb.Update()
	mustState(t, lb, button.StatePressed)
	assertNoPanic(t, "Draw Pressed", func() { lb.Draw(dst) })

	// Disabled
	lb.SetEnabled(false)
	mustState(t, lb, button.StateDisabled)
	assertNoPanic(t, "Draw Disabled", func() { lb.Draw(dst) })
}

// T-05: Draw styled border + padding no panic [AC-6]
//
// A LabeledButton with a non-default Style (border + padding) must still
// Draw without panic; padding shrinks the centering box (T-13 covers the
// arithmetic).
func TestLabeledButton_DrawStyledWithPadding(t *testing.T) {
	src := newFakeSource(5, 5)
	lb := newLabeled(t, src, "Go", 10)
	lb.SetStyle(button.Style{Border: color.Black, BorderWidth: 2, Padding: 6})
	lb.SetBounds(image.Rect(0, 0, 50, 50))
	dst := ebiten.NewImage(60, 60)

	assertNoPanic(t, "Draw with border+padding", func() { lb.Draw(dst) })
}

// T-06: Draw empty Text skips text path [AC-6]
//
// Guard 4: empty Text must short-circuit the text draw without touching the
// Font (so a nil-font + empty-text button would also be safe, and a real
// font + empty text never asks the font to draw zero glyphs oddly).
func TestLabeledButton_DrawEmptyTextSkipsText(t *testing.T) {
	src := newFakeSource(5, 5)
	lb := newLabeled(t, src, "", 10)
	lb.SetBounds(image.Rect(0, 0, 40, 20))
	dst := ebiten.NewImage(50, 30)

	assertNoPanic(t, "Draw empty text", func() { lb.Draw(dst) })
}

// T-07: Draw nil Font skips text path [AC-6]
//
// Guard 3: a LabeledButton constructed with a nil Font must Draw without
// panic even when Text is non-empty. Font.FontText.Draw already no-ops on a
// nil source, but the widget guard avoids even building the text op.
func TestLabeledButton_DrawNilFontSkipsText(t *testing.T) {
	src := newFakeSource(5, 5)
	lb := New(button.New(button.WithSource(src)), nil, "Hi", 8)
	lb.SetBounds(image.Rect(0, 0, 10, 10))
	dst := ebiten.NewImage(10, 10)

	assertNoPanic(t, "Draw nil Font", func() { lb.Draw(dst) })
}

// T-08: Draw zero-value LabeledButton no panic [AC-6]
//
// Guard 2: a `var lb0 LabeledButton` has a nil embedded *button.Button; Draw
// must bail out before dereferencing it. Calling promoted Update/State on
// such a zero-value panics (Go nil deref) — that is caller misuse, not a
// Draw concern (SPEC §6).
func TestLabeledButton_DrawZeroValueNoPanic(t *testing.T) {
	var lb0 LabeledButton
	dst := ebiten.NewImage(2, 2)

	assertNoPanic(t, "Draw zero-value LabeledButton", func() { lb0.Draw(dst) })
}

// T-09: Draw dst nil no panic [AC-5, AC-6]
//
// Guard 1: a nil destination image is a caller error the widget absorbs
// rather than panicking inside ebiten's draw path.
func TestLabeledButton_DrawNilDstNoPanic(t *testing.T) {
	src := newFakeSource(5, 5)
	lb := newLabeled(t, src, "X", 10)
	lb.SetBounds(image.Rect(0, 0, 40, 20))

	assertNoPanic(t, "Draw nil dst", func() { lb.Draw(nil) })
}

// T-10: insetRect clamps per-axis [AC-6]
//
// insetRect shrinks a rect by pad on every edge but clamps pad per-axis so
// the box never inverts: each inset = min(pad, dim/2); pad<0 → 0; the
// fully-collapsed result is Empty() (a zero-height center line is valid).
func TestInsetRect_ClampsPerAxis(t *testing.T) {
	cases := []struct {
		name string
		r    image.Rectangle
		pad  int
		want image.Rectangle
	}{
		{
			// dy=10 → dy/2=5; py=min(6,5)=5 shrinks symmetrically so Max.Y
			// also recedes (SPEC §4: r.Max.Y-py), matching T-13's symmetric
			// semantics. Collapsed box is Empty() (Dy()==0).
			name: "pad=6 on 20x10 box → px=6 py=5",
			r:    image.Rect(10, 10, 30, 20),
			pad:  6,
			want: image.Rect(16, 15, 24, 15),
		},
		{
			name: "pad=100 collapses to center line (Empty)",
			r:    image.Rect(10, 10, 30, 20),
			pad:  100,
			want: image.Rect(20, 15, 20, 15),
		},
		{
			name: "negative pad treated as 0",
			r:    image.Rect(0, 0, 10, 10),
			pad:  -3,
			want: image.Rect(0, 0, 10, 10),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := insetRect(tc.r, tc.pad)
			if got != tc.want {
				t.Fatalf("insetRect(%v, %d) = %v, want %v", tc.r, tc.pad, got, tc.want)
			}
		})
	}

	// Explicit Empty() assertion for the collapse case.
	if r := insetRect(image.Rect(10, 10, 30, 20), 100); !r.Empty() {
		t.Fatalf("collapse case r=%v, want Empty()", r)
	}
}

// T-11: textOpForRect align + center [AC-7]
//
// textOpForRect must set both Align options to AlignCenter and translate the
// GeoM to the rect's geometric center. The translation lives at GeoM
// column index 2 (SPEC §5): Element(0,2)=cx, Element(1,2)=cy.
func TestTextOpForRect_AlignAndCenter(t *testing.T) {
	c := color.NRGBA{R: 1, G: 2, B: 3, A: 4}
	cases := []struct {
		name   string
		r      image.Rectangle
		wantCX float64
		wantCY float64
	}{
		{"origin 10x10", image.Rect(0, 0, 10, 10), 5, 5},
		{"offset 20x20", image.Rect(10, 10, 30, 30), 20, 20},
		{"negative 10x10", image.Rect(-5, -5, 5, 5), 0, 0},
		{"unit 1x1 (half-open center)", image.Rect(0, 0, 1, 1), 0, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op := textOpForRect(tc.r, c)
			if op == nil {
				t.Fatal("textOpForRect returned nil op")
			}
			if op.PrimaryAlign != text.AlignCenter {
				t.Fatalf("PrimaryAlign = %v, want AlignCenter", op.PrimaryAlign)
			}
			if op.SecondaryAlign != text.AlignCenter {
				t.Fatalf("SecondaryAlign = %v, want AlignCenter", op.SecondaryAlign)
			}
			tx := op.GeoM.Element(0, 2)
			ty := op.GeoM.Element(1, 2)
			if !approx(tx, tc.wantCX) {
				t.Fatalf("GeoM tx = %v, want %v", tx, tc.wantCX)
			}
			if !approx(ty, tc.wantCY) {
				t.Fatalf("GeoM ty = %v, want %v", ty, tc.wantCY)
			}
		})
	}
}

// T-12: textOpForRect nil color leaves scale identity [AC-5, AC-7]
//
// A nil TextColor must leave op.ColorScale at the identity (1,1,1,1) so the
// font's default color is shown (SPEC §6). Verified against a fresh
// &text.DrawOptions{} baseline.
func TestTextOpForRect_NilColorLeavesScaleIdentity(t *testing.T) {
	op := textOpForRect(image.Rect(0, 0, 10, 10), nil)
	if op == nil {
		t.Fatal("textOpForRect returned nil op")
	}
	if op.PrimaryAlign != text.AlignCenter ||
		op.SecondaryAlign != text.AlignCenter {
		t.Fatalf("aligns = (%v,%v), want (AlignCenter,AlignCenter)",
			op.PrimaryAlign, op.SecondaryAlign)
	}
	if !approx(op.GeoM.Element(0, 2), 5) {
		t.Fatalf("GeoM tx = %v, want 5", op.GeoM.Element(0, 2))
	}
	if !approx(op.GeoM.Element(1, 2), 5) {
		t.Fatalf("GeoM ty = %v, want 5", op.GeoM.Element(1, 2))
	}

	// Identity baseline: a freshly constructed DrawOptions whose ColorScale
	// has not been touched reports R==G==B==A==1.
	if op.ColorScale.R() != 1 || op.ColorScale.G() != 1 ||
		op.ColorScale.B() != 1 || op.ColorScale.A() != 1 {
		t.Fatalf("ColorScale = (%v,%v,%v,%v), want identity (1,1,1,1)",
			op.ColorScale.R(), op.ColorScale.G(), op.ColorScale.B(), op.ColorScale.A())
	}
}

// T-13: padding shrinks centering box (composition) [AC-4, AC-7]
//
// Composition check: insetRect + textOpForRect together must center text in
// the padding-inset box, not the full bounds. No Font spy is needed — the
// box center feeds straight into the translation.
func TestInsetRect_TextOpForRect_PaddingShrinksCenter(t *testing.T) {
	r := insetRect(image.Rect(0, 0, 20, 20), 4)
	if r != image.Rect(4, 4, 16, 16) {
		t.Fatalf("insetRect(Rect(0,0,20,20),4) = %v, want Rect(4,4,16,16)", r)
	}

	op := textOpForRect(r, nil)
	if op == nil {
		t.Fatal("textOpForRect returned nil op")
	}
	// Center of (4,4,16,16) = (10,10).
	if !approx(op.GeoM.Element(0, 2), 10) {
		t.Fatalf("GeoM tx = %v, want 10 (center of padded box)", op.GeoM.Element(0, 2))
	}
	if !approx(op.GeoM.Element(1, 2), 10) {
		t.Fatalf("GeoM ty = %v, want 10 (center of padded box)", op.GeoM.Element(1, 2))
	}
}
