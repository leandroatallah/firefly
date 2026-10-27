# button

Pointer-driven leaf UI widget with a four-state machine and an armed-press
click model. Headless-constructible (uses ebiten's software vector draw path,
no GPU/`RunGame` required).

## States

| State         | Meaning                                          |
|---------------|--------------------------------------------------|
| `StateIdle`    | Enabled, pointer outside bounds                  |
| `StateHover`   | Enabled, pointer over bounds, not armed          |
| `StatePressed` | Armed: press started inside, pointer held inside |
| `StateDisabled`| Ignores all pointer input                        |

## Construct

```go
b := button.New(
    button.WithSource(src),                   // inject a pointer.Source; nil → pointer.Current() at call time
)
b.SetBounds(image.Rect(10, 10, 100, 40))      // half-open hit-rect (Max edge is outside)
b.SetOnClick(func() { /* click */ })         // callback may be nil
b.SetStyle(button.Style{                      // zero-value Style is usable; nil colors → per-state defaults
    BgIdle:      color.NRGBA{R: 230, A: 255},
    BgHover:     color.NRGBA{R: 200, B: 220, A: 255},
    BgPressed:   color.NRGBA{R: 150, B: 180, A: 255},
    BgDisabled:  color.NRGBA{R: 90, A: 255},
    Border:      color.NRGBA{A: 255},
    BorderWidth: 2,
    Padding:     4, // reserved for game-layer text/icon wrapper; not rendered by Draw
})
```

**Zero-value:** a `var b Button` has `enabled==false`; make it interactive with
`New` (sets `enabled=true`) or an explicit `b.SetEnabled(true)`.

## Lifecycle

Call once per game frame, `Draw` whenever you render:

```go
b.Update() // advance state machine one tick
b.Draw(dst) // fill background + border; does not mutate state
```

## Click semantics (armed-press model)

- A **press inside** arms the button and sets `StatePressed`.
- **Release inside while armed** fires `OnClick` exactly once → `StateHover`.
- **Leaving bounds while held disarms** (no re-arm on re-enter); release can no
  longer fire. Mirrors the sibling `drag` package (story 076).
- A **press started outside** never arms; release inside lands `StateIdle`
  (the press didn't belong to this widget), not `Hover`.
- **Second `Update` in the same release tick** does not refire (armed is cleared
  before firing).

## Enable / disable

```go
b.SetEnabled(false) // clears armed + pressedHere, snaps to StateDisabled
b.SetEnabled(true)  // snaps to StateIdle (does NOT read pointer); next Update recomputes Hover
```

## Accessors

| Method          | Notes                                              |
|-----------------|----------------------------------------------------|
| `State()`       | current state                                       |
| `Bounds()`/`SetBounds(r)` | hit-rect (mirrors exported `Rect` field) |
| `Source()`      | installed `pointer.Source` (may be nil)            |
| `Enabled()`     | interactive flag                                    |
| `SetOnClick(f)` | `f` may be nil                                     |
| `SetStyle(s)`   | per-state colors + border                           |

## Conventions

- Screen-pixel `int` coordinates.
- Single-threaded (no mutex).
- Half-open hit-test: `point >= Min && point < Max` (matches `image.Rectangle.Contains` and `drag`).
- `Draw` is safe on a fully zero-value `Button{}` (empty bounds → no pixels, nil colors → defaults).