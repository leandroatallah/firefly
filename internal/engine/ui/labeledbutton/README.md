# labeledbutton

Thin engine-layer wrapper that composes a `*button.Button` (story 077) with a
centered text label drawn from a `font.FontText`. Pointer-embeds `*button.Button`
so every accessor and the `Update` state machine promote unchanged; only `Draw`
is overridden to layer a centered text label on top of the button background.
The wrapped leaf `Button` stays font-free (077 AC-1 intact): font loading and
text layout are this wrapper's responsibility, never the leaf widget's.

Headless-constructible (uses ebiten's software text path, no GPU/`RunGame`
required).

## Construct

```go
b := button.New(button.WithSource(src))       // leaf widget, caller-owned
b.SetBounds(image.Rect(10, 10, 100, 40))      // half-open hit-rect (Max edge is outside)
b.SetStyle(button.Style{BorderWidth: 2, Padding: 4}) // Padding is honored as a text inset here

lb := labeledbutton.New(
    b,                                        // may be nil → Draw no-ops (guard 2)
    fontText,                                 // *font.FontText; nil → skips text (guard 3)
    "End Turn",                               // text; "" → skips text (guard 4)
    12,                                       // font size (float64); 0 forwarded as-is
)
lb.TextColor = color.NRGBA{R: 230, A: 255}    // optional; nil → font default color
```

**Zero-value:** a `var lb LabeledButton` has a nil embedded `*button.Button`;
`Draw` no-ops (guard 2). Calling promoted `Update`/`State`/`Bounds` on a
nil-embedded zero-value panics (Go nil deref) — caller misuse, not a `Draw`
concern.

## Lifecycle

Call once per game frame, `Draw` whenever you render:

```go
lb.Update() // promoted: advance the embedded Button's state machine one tick
lb.Draw(dst) // draw background + border (via Button.Draw), then centered text
```

## Draw guards (defensive order)

1. `dst == nil` — return (caller error absorbed).
2. `lb.Button == nil` — return (zero-value / `New(nil, …)`).
3. `lb.Font == nil` — skip text (background already drawn).
4. `lb.Text == ""` — skip text.

`Font.source == nil` is handled internally by `font.FontText.Draw` (no-op); no
extra guard. `Draw` does **not** mutate `Button` state.

## Promoted API (from embedded `*button.Button`)

Every method/field below is available on a `*LabeledButton` unchanged —
re-declaration is intentionally avoided (thin wrapper contract, SPEC §2).

| Method / field        | Notes                                              |
|-----------------------|----------------------------------------------------|
| `Update()`            | advance state machine one tick                     |
| `State()`             | current `button.State`                             |
| `Bounds()`/`SetBounds(r)` | hit-rect (mirrors exported `Rect` field)       |
| `Source()`            | installed `pointer.Source` (may be nil)            |
| `Enabled()`           | interactive flag                                   |
| `SetEnabled(bool)`    | enable/disable (snaps state)                       |
| `SetOnClick(f)`       | `f` may be nil                                     |
| `SetStyle(s)`         | per-state colors + border + `Padding` (text inset) |
| `OnClick` (field)     | the current callback                               |

## Wrapper fields (this package only)

| Field        | Type              | Notes                                                   |
|--------------|-------------------|---------------------------------------------------------|
| `Font`       | `*font.FontText`  | nil → text skipped                                      |
| `Text`       | `string`          | empty → text skipped; i18n swap updates live            |
| `FontSize`   | `float64`         | forwarded to `font.FontText.Draw` as-is (no guard)      |
| `TextColor`  | `color.Color`     | nil → identity ColorScale (font default color shows)    |

## Centering

Text is centered via `text.LayoutOptions{PrimaryAlign: AlignCenter,
SecondaryAlign: AlignCenter}` + `op.GeoM.Translate` to the rect center — the
same approach as `render/screenutil.DrawCenteredText`, but parametrized on an
arbitrary rect (no `config` import). `Style.Padding` shrinks the centering box
symmetrically (clamped per-axis so the box never inverts; negative padding
treated as 0). State-agnostic text color in v1: the background already conveys
state via `Style.Bg*`; the label stays at `TextColor` even when disabled.

## Conventions

- Screen-pixel `int` coordinates for `Bounds`; `float64` font size (matches
  `font.FontText.Draw`).
- Single-threaded (no mutex).
- Half-open hit-test (inherited from `button`): `point >= Min && point < Max`.
- `Draw` is safe on a fully zero-value `LabeledButton{}` (nil embedded Button →
  no-op) and on `New(nil, …)`.
- No `_ = variable` pattern in production code.
