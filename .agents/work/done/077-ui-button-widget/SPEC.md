# SPEC — 077-ui-button-widget

Package `internal/engine/ui/button`. Pointer-driven button widget. Mirrors `internal/engine/ui/drag` (story 076) conventions: rect half-open hit-test (`pointInRect`, Min inclusive / Max exclusive), `pointer.Source` injection, `nil` source → `pointer.Current()` at call time, screen-pixel `int` coordinates, single-threaded (no mutex).

## 0. Imports [AC-1]

```
import (
    "image"
    "image/color"
    "github.com/hajimehoshi/ebiten/v2"
    "github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)
```
Forbidden: `kit`, `game`, `internal/engine/physics/*`, fp16. No `time`, no `sync`.

## 1. Types [AC-2, AC-3, AC-4]

```go
type State int
const (
    StateIdle State = iota
    StateHover
    StatePressed
    StateDisabled
)

type Style struct {
    BgIdle, BgHover, BgPressed, BgDisabled color.Color
    Border                                 color.Color
    BorderWidth, Padding                   int
}

type Button struct {
    Bounds  image.Rectangle
    Style   Style
    OnClick func()
    source  pointer.Source // nil → pointer.Current() at call time
    state   State          // zero value == StateIdle
    armed   bool           // set on just-pressed-inside, cleared on leave/release
    enabled bool          // default true; zero-value Button usable
}

type Option func(*Button)

func New(opts ...Option) *Button
func WithSource(s pointer.Source) Option  // panic("button: WithSource(nil)") if s==nil
```

**Zero-value `Button{}`:** `source==nil` → `pointer.Current()`; `enabled` defaults to `true` via `New` OR via lazy init in `Update()`/`SetEnabled` (see §6 preconditions). `Style{}` usable (Draw applies defaults for nil colors).

## 2. Accessors / Mutators [AC-8]

```go
func (b *Button) State() State
func (b *Button) Bounds() image.Rectangle          // returns b.Bounds field
func (b *Button) SetBounds(r image.Rectangle)
func (b *Button) SetOnClick(f func())             // f may be nil
func (b *Button) SetStyle(s Style)
func (b *Button) Enabled() bool
func (b *Button) SetEnabled(on bool)
func (b *Button) Source() pointer.Source           // for tests; may be nil
```

## 3. SetEnabled [AC-5]

```
SetEnabled(on):
  b.enabled = on
  if !on:
    b.armed = false
    b.state = StateDisabled
  else:
    b.state = StateIdle   // next Update recomputes Hover (AC-5 edge)
    // armed stays false (was cleared only via disable or release)
```
post: `Enabled()==on`; if `!on` → `State()==StateDisabled` && `armed==false`.

## 4. Update — State Machine [AC-6, AC-7]

```
Update():
  if !b.enabled: return                       // Disabled ignores all input
  src := b.source; if src==nil: src = pointer.Current()
  x, y := src.Position()
  inside := pointInRect(x, y, b.Bounds)
  held := src.IsButtonPressed(ButtonPrimary)
  justP := src.IsButtonJustPressed(ButtonPrimary)
  justR := src.IsButtonJustReleased(ButtonPrimary)

  # RELEASE PATH (precedence, like drag §AC-7)
  if b.armed && justR:
    b.armed = false
    if inside:
      if b.OnClick != nil: b.OnClick()       # fire exactly once
      b.state = StateHover
    else:
      b.state = StateIdle
    return

  # PRESS PATH
  if justP && inside && held:                 # arm only on press inside
    b.armed = true
    b.state = StatePressed
    return

  # held / hover body (armed or not)
  if b.armed:
    if held:
      b.state = inside ? StatePressed : StateIdle  # disarmed-on-leave; armed flag stays but click blocked
      # NOTE: armed stays true so re-enter-while-held shows Idle (no re-arm), and release-inside still fires? NO.
    else:
      # held false but no justR this tick (edge): treated as idle release; clear armed
      b.armed = false; b.state = StateHover if inside else StateIdle
    return

  # not armed
  if held && inside && !justP:
    b.state = StateHover           # pressed started outside → hover not press
  else if inside:
    b.state = StateHover
  else:
    b.state = StateIdle
```

**Disarm semantics clarification (AC-6 edge cases):**
- armed && held && pointer outside → `StateIdle`, armed flag remains set false (disarmed). Key rule: once disarmed by leaving bounds while held, dragging back inside while still held → `StateHover` (not Pressed, no re-arm), release inside → no click.
- Therefore track `disarmed` collapse: when armed && outside-lasting, set `armed=false` so re-enter shows Hover. Implement via:
  ```
  if b.armed && held:
    if !inside:
      b.armed = false; b.state = StateIdle   # disarm, no click possible
    else:
      b.state = StatePressed
    return
  ```
- Release path requires `b.armed` true to fire. Disarmed release → falls through to not-armed body → `StateIdle`/`StateHover` (no click).

**Idempotent double-Update same tick:** release path clears `armed` before `OnClick`. Second `Update` same tick: `justR` still true but `armed==false` → release path skipped → not-armed body → Hover/Idle. No double-fire.

## 5. Hit-test [AC-6 edge]

```go
func pointInRect(x, y int, r image.Rectangle) bool {
    return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}
```
- Matches `image.Rectangle.Contains` (half-open). Point at `Max.X`/`Max.Y` → outside. Consistent with drag package.

## 6. Draw [AC-9]

```
Draw(dst):
  s := b.Style
  bg := pick by b.state: StateHover→s.BgHover, StatePressed→s.BgPressed,
                   StateDisabled→s.BgDisabled, else→s.BgIdle
  if bg==nil: bg = defaultColor(state)   # StateIdle→opaque white-ish; others solid
  fillRect(dst, b.Bounds, bg)
  if s.BorderWidth>0 && s.Border!=nil:
    strokeRect(dst, b.Bounds, s.Border, s.BorderWidth)
```
Uses only `ebiten.NewImage`, `Fill` via `vector.DrawFilledRect` OR per-pixel `Set` on a temp image — must be headless-constructible. No GPU/RunGame. `Padding` reserved field; no text rendering (game composes text/icon wrapper).
post: `Draw` does not mutate Button state; safe on zero-value `Button{}`.

## 7. Red Phase Test Scenarios [AC-10]

Mock inventory (package-local `mocks_test.go`, mirror drag package):
- `fakeSource` — copy of drag `fakeSource` (maps for pressed/justPressed/justReleased, `setPos/press/hold/release` helpers).
- No other mocks needed (`OnClick` recorded via `*int` counter closure).

Bounds fixture: `r := image.Rect(10,10,20,20)` → inside (15,15); outside (5,5); Max-edge (20,20) outside.

```
T-01 idle→hover→pressed→click→hover
  pre:  btn enabled, source pos (5,5) (outside), no held
  act:  Update()                                    # Idle
  post: State()==StateIdle
  act:  setPos(15,15); Update()
  post: State()==StateHover
  act:  press(Primary); Update()
  post: State()==StatePressed, armed==true
  act:  release(Primary); Update()
  post: OnClick fired once, State()==StateHover

T-02 press-outside-no-click
  pre:  pos (5,5) outside
  act:  press(Primary); Update()
  act:  hold; setPos(15,15); Update()
  post: State()==StateHover (drag-in while held), OnClick 0
  act:  release(Primary); Update()
  post: OnClick 0, State()==StateIdle

T-03 press-inside-drag-out-release-out-no-click
  act:  pos (15,15); press; Update() → Pressed armed
  act:  hold; setPos(5,5); Update()
  post: State()==StateIdle, armed==false (disarmed)
  act:  release; Update()
  post: OnClick 0, State()==StateIdle

T-04 press-inside-drag-out-release-in-no-click
  act:  pos (15,15); press; Update() → Pressed armed
  act:  hold; setPos(5,5); Update() → disarmed Idle
  act:  hold; setPos(15,15); Update()
  post: State()==StateHover (no re-arm), armed==false
  act:  release; Update()
  post: OnClick 0, State()==StateHover

T-05 disabled-blocks-hover-press-click
  pre:  SetEnabled(false)
  act:  setPos(15,15); Update()
  post: State()==StateDisabled
  act:  press; Update(); hold; Update(); release; Update()
  post: OnClick 0, State()==StateDisabled

T-06 disable-mid-press-clears-armed-no-click
  act:  press inside; Update() → Pressed armed
  act:  SetEnabled(false)
  post: State()==StateDisabled, armed==false, Enabled()==false
  act:  release; Update()
  post: OnClick 0, State()==StateDisabled

T-07 re-enable→Idle-then-Hover
  pre:  SetEnabled(false); SetEnabled(true)
  post: State()==StateIdle, Enabled()==true
  act:  setPos(15,15); Update()
  post: State()==StateHover

T-08 OnClick-fires-once-no-double-fire
  act:  pos inside; press; Update()
  act:  release; Update()    # fires
  act:  Update()              # second call same release tick
  post: OnClick counter==1

T-09 bounds hit-test edge
  act:  setPos(10,10); Update()         # Min inclusive
  post: State()==StateHover
  act:  setPos(20,20); Update()         # Max exclusive
  post: State()==StateIdle
  act:  setPos(19,19); Update()
  post: State()==StateHover

T-10 WithSource-nil-panics
  pre:  -
  act:  New(WithSource(nil))
  post: panic("button: WithSource(nil)")

T-11 OnClick-nil-no-panic
  pre:  btn.OnClick==nil
  act:  pos inside; press; Update(); release; Update()
  post: no panic, State()==StateHover

T-12 zero-value Button usable
  pre:  var b Button; b.SetBounds(r); b.SetOnClick(counter); (no New)
  act:  pointer.SetSource(fakeSource) via package var override OR b.SetSource via WithSource... 
  note: zero-value has source==nil → uses pointer.Current(); tests inject via pointer.SetSource(fs) + defer pointer.RestoreSource()
  post: full cycle works, OnClick fires once
```

## 8. Coverage Gate [AC-11]

- `go test -cover ./internal/engine/ui/button` ≥ 80%.
- `go build ./internal/engine/...` clean.
- `go vet ./internal/engine/ui/button` clean.
- No `_ = variable` in `button.go` production code.

## 9. Contract Mapping

No new contract interface in `internal/engine/contracts/`. `Button` is a concrete struct (leaf widget), not a contract. Reuses existing `pointer.Source` contract (story 075). Mock Generator: **SKIP** (no new contracts).

## 10. Pipeline

No new contracts → skip Mock Generator. Next: **TDD Specialist** (write `button_test.go` + `mocks_test.go` from §7), then **Feature Implementer** (write `button.go`).