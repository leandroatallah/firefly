# SPEC — 075-pointer-input-context

**Branch:** `075-pointer-input-context`
**Epic:** `card-ui` → [EPIC.md](../../epics/card-ui/EPIC.md)
**Source story:** [USER_STORY.md](USER_STORY.md)
**Context:** Input → new sub-package `internal/engine/input/pointer` (engine layer).

New module dependency: `github.com/hajimehoshi/ebiten/v2/inpututil` (add to `go.mod` requires block).

---

## 1. Public Surface [AC-1, AC-2, AC-3]

Package `internal/engine/input/pointer`. Imports: `github.com/hajimehoshi/ebiten/v2`, `github.com/hajimehoshi/ebiten/v2/inpututil`, stdlib only. No `kit`/`game`.

### 1.1 Button enum

```go
type Button int

const (
    ButtonPrimary Button   = iota // maps to ebiten.MouseButtonLeft
    ButtonSecondary               // maps to ebiten.MouseButtonRight
)
```

Mapping helper (unexported):

```go
func (b Button) ebitenMouseButton() ebiten.MouseButton {
    switch b {
    case ButtonPrimary:   return ebiten.MouseButtonLeft
    case ButtonSecondary: return ebiten.MouseButtonRight
    default:              return ebiten.MouseButtonLeft // safe default
    }
}
```

Default must satisfy AC-3; unknown value choice validated by test.

### 1.2 Source interface

```go
type Source interface {
    Position() (x, y int)
    IsButtonPressed(Button) bool
    IsButtonJustPressed(Button) bool
    IsButtonJustReleased(Button) bool
}
```

Consumers (drag controller, button widget — later stories) depend on `Source`, not on the concrete type.

---

## 2. Default Source + Swap API [AC-4, AC-6]

### 2.1 MouseSource

```go
type MouseSource struct{} // zero-value, stateless

func (MouseSource) Position() (int, int) {
    return cursorPosition()  // swappable var, see §3
}

func (MouseSource) IsButtonPressed(b Button) bool {
    return isMouseButtonPressed(b.ebitenMouseButton())
}

func (MouseSource) IsButtonJustPressed(b Button) bool {
    return isMouseButtonJustPressed(b.ebitenMouseButton())
}

func (MouseSource) IsButtonJustReleased(b Button) bool {
    return isMouseButtonJustReleased(b.ebitenMouseButton())
}
```

### 2.2 Global accessor

```go
//nolint:gochecknoglobals
var (
    current Source = MouseSource{}
    previous []Source // stack for RestoreSource
)

// Current returns the active pointer Source (default MouseSource).
// Returns the package default (MouseSource) when no SetSource has been called.
// Never returns nil.
func Current() Source { return current }

// SetSource pushes the current source onto a restore stack
// and installs s as the new active source.
// Panics if s == nil.
func SetSource(s Source) {
    if s == nil { panic("pointer: SetSource(nil)") }
    previous = append(previous, current)
    current = s
}

// RestoreSource pops the most recent SetSource.
// If no prior SetSource, restores MouseSource (the package default).
// Never panics; never returns Current() to nil.
func RestoreSource() {
    if len(previous) == 0 {
        current = MouseSource{}
        return
    }
    n := len(previous) - 1
    current = previous[n]
    previous = previous[:n]
}
```

Post-conditions (checkable one-liners):
- `Current() != nil` — after every `SetSource`/`RestoreSource` call.
- `SetSource(nil)` → `panic` recovered true.
- `RestoreSource()` after no `SetSource` → `Current()` returns `MouseSource{}` value equal (same type) to the package default.

---

## 3. Swappable Function Vars [AC-5]

Mirror the existing `input.isKeyPressed` pattern (`internal/engine/input/input.go`). All Ebitengine global access goes through unexported package-level vars:

```go
var (
    cursorPosition            = ebiten.CursorPosition
    isMouseButtonPressed      = ebiten.IsMouseButtonPressed
    isMouseButtonJustPressed  = inpututil.IsMouseButtonJustPressed
    isMouseButtonJustReleased = inpututil.IsMouseButtonJustReleased
)
```

Tests override these vars (per-test), `defer`-restore. This is the only seam — `Source` is NOT mocked via contract because it has no business logic to fake.

Rationale lives in NOTES.md.

---

## 4. Red Phase — Test Scenarios [AC-7]

File: `internal/engine/input/pointer/pointer_test.go`, package `pointer`.

Each defer restores the original var(s) + `RestoreSource` if state mutated.

```
T-P1: Button.ebitenMouseButton maps primary→Left, secondary→Right, unknown→Left
  pre:  -
  act:  ButtonPrimary.ebitenMouseButton(), ButtonSecondary.ebitenMouseButton(), Button(99).ebitenMouseButton()
  post: ==ebiten.MouseButtonLeft, ==ebiten.MouseButtonRight, ==ebiten.MouseButtonLeft

T-P2: MouseSource.Position returns swappable cursor pos
  pre:  cursorPosition = func()(int,int){return 10,20}; defer restore
  act:  MouseSource{}.Position()
  post: x==10, y==20

T-P3: IsButtonPressed true/false per swapped var
  pre:  isMouseButtonPressed = func(ebiten.MouseButton)bool{return true} (case A); {...return false} (case B)
  act:  MouseSource{}.IsButtonPressed(ButtonPrimary)
  post: A==true, B==false

T-P4: IsButtonJustPressed true/false per swapped var
  pre:  isMouseButtonJustPressed swapped (true then false)
  act:  MouseSource{}.IsButtonJustPressed(ButtonSecondary)
  post: matches swapped retval

T-P5: IsButtonJustReleased true/false per swapped var
  pre:  isMouseButtonJustReleased swapped (true then false)
  act:  MouseSource{}.IsButtonJustReleased(ButtonPrimary)
  post: matches swapped retval

T-P6: JustPressed/JustReleased independent per button — same tick same source returns same value when var stable
  pre:  isMouseButtonJustPressed = func(b ebiten.MouseButton)bool{ return b==ebiten.MouseButtonLeft }
  act:  MouseSource{}.IsButtonJustPressed(ButtonPrimary) called twice
  post: both calls identical (no internal state mutation in Source)

T-P7: Current() default is MouseSource
  pre:  fresh package state (test runs first or after RestoreSource at setup)
  act:  Current()
  post: reflect.TypeOf(Current()) == reflect.TypeOf(MouseSource{})

T-P8: SetSource then Current() returns injected fake
  pre:  fake := fakeSource{} (test-local struct implementing Source)
  act:  SetSource(fake); c := Current(); RestoreSource()
  post: c == fake (pointer-equal or type-equal via type assertion success); Current() after restore == MouseSource{}

T-P9: SetSource(nil) panics
  pre:  -
  act:  defer recover; SetSource(nil)
  post: recovered != nil; Current() != nil (unchanged, default MouseSource)

T-P10: RestoreSource with no prior SetSource is no-op-safe, Current != nil
  pre:  ensure no pending SetSource (drain via repeated RestoreSource in setup)
  act:  RestoreSource(); c := Current()
  post: c != nil; type == MouseSource{}

T-P11: nested SetSource stack pops LIFO
  pre:  f1, f2 test fakes
  act:  SetSource(f1); SetSource(f2); c2 := Current(); RestoreSource(); c1 := Current(); RestoreSource(); c0 := Current()
  post: c2==f2, c1==f1, c0 type==MouseSource{}
```

### Mock / fake inventory (test-local, in pointer_test.go)

- `type fakeSource struct{ x,y int; pressed, justPressed, justReleased map[Button]bool }` — implements all four Source methods from in-memory maps. Used by T-P8, T-P11. No `internal/engine/mocks/` entry: package-local only (constitution: package-local mocks → `mocks_test.go` or in-file).
- No contract mock in `internal/engine/contracts/` — `Source` lives in `input/pointer`, mirrors the existing in-package swappable-var idiom.

### Test data

- Button map literal: `{ButtonPrimary: ebiten.MouseButtonLeft, ButtonSecondary: ebiten.MouseButtonRight, Button(99): ebiten.MouseButtonLeft}` for T-P1.
- Fake source position: `(42, 7)` (arbitrary non-zero to detect passthrough).

---

## 5. Constraints / Pre-conditions

- `inner`/outer reads never cache; every call hits the swapped var (waits at test-time determinism).
- Single-threaded assumed; no mutex on `current` (matches `CommandsReader` precedent).
- No `time.Sleep`; no `ebiten.RunGame`; no GPU calls. Tests touch only the swapped vars and Source state machine.
- `Source` and `MouseSource` are pure (no methods mutate receiver); all source logic is delegation.

## 6. Pre-conditions / Post-conditions (summary)

- After `SetSource(s)`: `Current() == s`; len(previous) incremented by 1.
- After `RestoreSource()`: previous stack length decreased by 1, or unchanged if empty (current reset to `MouseSource{}`).
- Invariant: `Current() != nil` at every observable point.

## 7. Out of Scope (see NOTES.md for rationale)

- Touch / multi-touch sources.
- Visible gameplay (drag, button widget, scene).
- Pixel-accurate alpha hit-test.
- Concurrent-safe `Source.getNow` — not needed in single-threaded engine.