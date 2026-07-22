# SPEC — 076-drag-drop-controller

**Package:** `internal/engine/ui/drag` (new)
**Branch:** `076-drag-drop-controller`
**Imports:** stdlib, `image`, `internal/engine/input/pointer`. No `kit`/`game`.
**Depends on:** story 075 (`pointer.Source`, `pointer.ButtonPrimary`, `pointer.Current()`).

## 1. Interfaces [AC-2, AC-3]

```go
// internal/engine/ui/drag/drag.go

type Draggable interface {
    Bounds() image.Rectangle
    OnDragStart()
    OnDrag(x, y int)
    OnDrop(x, y int, accepted bool)
}

type DropZone interface {
    Bounds() image.Rectangle
    Accepts(Draggable) bool
    OnDropZoneEnter(Draggable)
    OnDropZone(Draggable, x, y int)
    OnDropZoneExit(Draggable)
}
```

## 2. DragController [AC-4, AC-8]

```go
type DragController struct {
    source    pointer.Source // nil → pointer.Current() at call time
    draggables []Draggable    // front-to-back; highest index = topmost
    dropZones  []DropZone     // front-to-back; highest index = topmost
    active     Draggable      // nil when idle
    hovered    DropZone       // nil when not over an accepting zone
}

func New(opts ...Option) *DragController // zero-source default; applies opts
type Option func(*DragController)
func WithSource(s pointer.Source) Option // panics if s == nil

func (c *DragController) Source() pointer.Source
func (c *DragController) Active() Draggable    // nil-safe accessor (AC-7 release path reads it)
func (c *DragController) Hovered() DropZone
func (c *DragController) Draggables() []Draggable
func (c *DragController) DropZones() []DropZone

func (c *DragController) RegisterDraggable(d Draggable)   // append front (highest idx)
func (c *DragController) RegisterDropZone(z DropZone)     // append front (highest idx)
func (c *DragController) UnregisterDraggable(d Draggable) // remove by identity; no-op if absent
func (c *DragController) UnregisterDropZone(z DropZone)   // remove by identity; no-op if absent
func (c *DragController) Update()                          // called once per tick
```

**Note on "front":** AC-4 + AC-8 say append = front, highest index = topmost. So `RegisterDraggable` appends to the tail; pick logic iterates from `len-1` down to `0` and returns first hit (topmost wins). "Front" = visually topmost = highest slice index.

**Panic contracts:**
- `RegisterDraggable(nil)` → `panic("drag: RegisterDraggable(nil)")`
- `RegisterDropZone(nil)` → `panic("drag: RegisterDropZone(nil)")`
- `WithSource(nil)` → `panic("drag: WithSource(nil)")`

## 3. Update Algorithm [AC-5, AC-6, AC-7]

```
source := c.source
if source == nil:
    source = pointer.Current()
x, y := source.Position()

switch:
  case source.IsButtonJustReleased(ButtonPrimary) && c.active != nil:
    // RELEASE PATH (AC-7) — release takes precedence over press in same tick
    if c.hovered != nil && c.hovered.Accepts(c.active):
        c.hovered.OnDropZone(c.active, x, y)
        c.hovered.OnDropZoneExit(c.active)
        c.active.OnDrop(x, y, true)
    else:
        c.active.OnDrop(x, y, false)
    c.active, c.hovered = nil, nil
    return

  case source.IsButtonJustPressed(ButtonPrimary) && c.active == nil:
    // PRESS PATH (AC-5) — topmost hit wins
    for i := len(c.draggables)-1; i >= 0; i--:
        d := c.draggables[i]
        if pointInRect(x, y, d.Bounds()):
            c.active = d
            d.OnDragStart()
            break
    // if no hit: c.active stays nil; fall through to move path (no-op with nil active)
    // intentional fallthrough — same tick should resolve hover for the just-started drag

  case source.IsButtonPressed(ButtonPrimary) && c.active != nil:
    // MOVE PATH (AC-6)
    // (no-op branch: covered by fallthrough after press)

if c.active != nil && source.IsButtonPressed(ButtonPrimary):
    // MOVE PATH body (AC-6) — recompute hover, fire transitions + over
    c.active.OnDrag(x, y)
    next := topmostAcceptingZone(c, x, y)   // nil if none
    if next != c.hovered:
        if c.hovered != nil:
            c.hovered.OnDropZoneExit(c.active)
        if next != nil:
            next.OnDropZoneEnter(c.active)
        c.hovered = next
    if c.hovered != nil:
        c.hovered.OnDropZone(c.active, x, y)
```

**Helpers (unexported):**
```go
func pointInRect(x, y int, r image.Rectangle) bool {
    return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}

// topmostAcceptingZone returns the highest-index zone whose Bounds contains
// (x,y) and whose Accepts(active) is true, else nil.
func (c *DragController) topmostAcceptingZone(x, y int) DropZone {
    for i := len(c.dropZones) - 1; i >= 0; i-- {
        z := c.dropZones[i]
        if pointInRect(x, y, z.Bounds()) && z.Accepts(c.active) {
            return z
        }
    }
    return nil
}
```

**State guards (edge cases, all ACs):**
- Press outside every bounds → `c.active` stays nil; no callbacks.
- Overlapping draggables → topmost (highest idx) wins; lower never get `OnDragStart`.
- Release on start pixel, no movement → `OnDragStart` (press tick) + `OnDrag`/hover at same pixel (move tick) + `OnDrop(pos, accepted)` (release tick). Hover resolved at release pos.
- Drag out then back in within one tick → `Exit` then `Enter` fire exactly once each; dedupe by identity (`next != c.hovered`), not by position.
- `Accepts(active) == false` → zone skipped entirely; never gets `OnDropZoneEnter`, even if pointer inside `Bounds()`. `topmostAcceptingZone` short-circuits on `!Accepts`.
- Two overlapping accepting zones → topmost hovered; lower never gets `Enter` while obscured.
- `UnregisterDraggable(active)` mid-drag → caller removes from slice; `c.active` may still point to it. **Decision:** `UnregisterDraggable` does NOT clear `c.active` (caller ownership per AC-8 edge case). But after unregister, `Update`'s release path will still fire `OnDrop` on the now-unregistered active. **Revised:** `UnregisterDraggable` clears `c.active` and `c.hovered` when removing the active draggable, and does NOT call `OnDropZoneExit`/`OnDrop` (caller owns cleanup). No further callbacks this drag.
- `UnregisterDropZone(hovered)` mid-drag → `c.hovered = nil`; `OnDropZoneExit` NOT auto-fired (caller removed it). Other unregister of non-hovered zone: just slice-remove.
- `Update` twice in one tick → second call: `IsButtonJustPressed` is already false (input layer edge-triggered), `IsButtonPressed` true → move path runs again (idempotent: transitions deduped, `OnDrag` + `OnDropZone` re-fire, which is correct per-tick semantics). Never starts a second drag (`active != nil` start guard + just-pressed false).
- Single-threaded; no mutex.

## 4. Register/Unregister Invariants [AC-8]

```
RegisterDraggable(d):
    if d == nil: panic("drag: RegisterDraggable(nil)")
    c.draggables = append(c.draggables, d)

RegisterDropZone(z):
    if z == nil: panic("drag: RegisterDropZone(nil)")
    c.dropZones = append(c.dropZones, z)

UnregisterDraggable(d):
    for i, dd := range c.draggables:
        if dd == d:  // identity
            c.draggables = append(c.draggables[:i], c.draggables[i+1:]...)
            if c.active == d:
                c.active, c.hovered = nil, nil  // no callbacks (caller owns cleanup)
            return

UnregisterDropZone(z):
    for i, zz := range c.dropZones:
        if zz == z:  // identity
            c.dropZones = append(c.dropZones[:i], c.dropZones[i+1:]...)
            if c.hovered == z:
                c.hovered = nil  // no OnDropZoneExit (caller removed it)
            return
```

## 5. Mock / Fake Inventory

**Package-local test fakes** (`mocks_test.go`, same package):
- `fakeSource` — copies `pointer/pointer_test.go` shape: `x, y int`, `pressed/justPressed/justReleased map[pointer.Button]bool`. Methods delegate to maps.
- `fakeDraggable` — `bounds image.Rectangle`, `acceptsDraggable bool`, callback counters (`starts, drags, drops int`), last-drop-accepted `bool`, last-pos `(x,y)`.
- `fakeDropZone` — `bounds image.Rectangle`, `accepts bool`, counters (`enters, overs, exits, drops int`), last-pos. `Accepts(_ Draggable) bool { return z.accepts }`.

**No `internal/engine/contracts/` additions.** `Draggable`/`DropZone` are package-local UI contracts, not engine-wide. `pointer.Source` is the only imported contract (already exists from story 075).

## 6. Red Phase Test Scenarios [AC-9]

All tests use a package-local `fakeSource`; no `ebiten.RunGame`, no `time.Sleep`. Button state driven by map mutation between `Update()` calls.

```
T-D1: topmost-wins pick [AC-5]
  pre:  ctrl with d0{Bounds:R(0,0,10,10)} at idx0, d1{Bounds:R(0,0,10,10)} at idx1
        src.justPressed[Primary]=true, src.pressed[Primary]=true, src@(5,5)
  act:  ctrl.Update()
  post: d1.starts==1, d0.starts==0, ctrl.Active()==d1

T-D2: miss = no drag [AC-5, edge]
  pre:  ctrl with d0{Bounds:R(0,0,10,10)}; src.justPressed=true, pressed=true, src@(50,50)
  act:  ctrl.Update()
  post: d0.starts==0, ctrl.Active()==nil

T-D3: drag-move + enter/exit/over transitions [AC-6]
  pre:  ctrl with d0{R(0,0,100,100)}, zone z0{R(40,40,60,60), accepts:true}
        tick1: justPressed=true, pressed=true, pos=(50,50)  → start d0, no zone yet
  act:  Update() x4 ticks:
        t1: (50,50) just+pressed → start; move body: hover=z0 → enter fired
        t2: (45,45) pressed → OnDrag; hover stays z0 → OnDropZone; no enter/exit
        t3: (30,30) pressed → OnDrag; hover=nil → exit fired
        t4: (50,50) pressed → OnDrag; hover=z0 → enter fired
  post: z0.enters==2, z0.exits==1, z0.overs==2 (t2,t4), d0.drags==3 (t2,t3,t4)

T-D4: drop-accepted [AC-7]
  pre:  active drag on d0, hovered=z0{accepts:true}, pos=(50,50)
  act:  src.justReleased=true, pressed=true; Update()
  post: z0.drops==1 (OnDropZone called), z0.exits==1 (after drop), d0.drops==1, d0.lastAccepted==true, ctrl.Active()==nil, ctrl.Hovered()==nil

T-D5: drop-rejected (non-accepting zone) [AC-7, edge]
  pre:  active drag on d0, pointer inside z0{accepts:false}; prior ticks: hover stays nil (Accepts=false skip)
  act:  justReleased=true; Update()
  post: d0.drops==1, d0.lastAccepted==false, z0.enters==0, z0.drops==0, z0.exits==0

T-D6: drop outside any zone [AC-7]
  pre:  active drag on d0, no zones contain pointer
  act:  justReleased=true; Update()
  post: d0.drops==1, d0.lastAccepted==false

T-D7: unregister-active mid-drag [AC-8, edge]
  pre:  active drag on d0; hovered=z0
  act:  ctrl.UnregisterDraggable(d0); then src.justReleased=true; Update()
  post: ctrl.Active()==nil, d0.drops==0 (no OnDrop after unregister), z0.exits==0 (no auto-exit), z0.drops==0

T-D8: unregister-hovered-zone mid-drag [AC-8, edge]
  pre:  active drag on d0, hovered=z0
  act:  ctrl.UnregisterDropZone(z0); then justReleased=true; Update()
  post: ctrl.Hovered()==nil, z0.exits==0 (NOT auto-fired), d0.drops==1, d0.lastAccepted==false

T-D9: multi-zone z-order [AC-6, edge]
  pre:  z0{R(0,0,100,100), accepts:true} at idx0, z1{R(0,0,100,100), accepts:true} at idx1
        active d0; pos=(50,50) pressed
  act:  Update()
  post: z1.enters==1, z0.enters==0 (topmost wins, lower obscured)

T-D10: Accepts=false skip [AC-6, edge]
  pre:  z0{R(0,0,100,100), accepts:false}, z1{R(0,0,100,100), accepts:true} at idx1
        active d0; pos=(50,50) pressed
  act:  Update()
  post: z1.enters==1, z0.enters==0 (z0 skipped despite containing pointer)

T-D11: nil-register panics [AC-8]
  pre:  ctrl
  act:  ctrl.RegisterDraggable(nil)
  post: panic with msg "drag: RegisterDraggable(nil)"
  (mirror for RegisterDropZone(nil) → "drag: RegisterDropZone(nil)")

T-D12: unregister-absent no-op [AC-8, edge]
  pre:  ctrl with d0; absent := &fakeDraggable{}
  act:  ctrl.UnregisterDraggable(absent); ctrl.UnregisterDropZone(&fakeDropZone{})
  post: no panic, ctrl.Draggables()==[d0], len(DropZones())==0

T-D13: Update twice same tick — no double-start [AC-5, edge]
  pre:  src.justPressed=true, pressed=true, pos=(5,5); d0{R(0,0,10,10)}
  act:  Update(); Update()
  post: d0.starts==1 (second call: justPressed already consumed → pressed-only → move path; drags==1)

T-D14: nil source falls back to pointer.Current() [AC-4]
  pre:  ctrl with zero Source; pointer.SetSource(fake); src.justPressed=true, pressed=true, pos=(5,5); d0{R(0,0,10,10)}
  act:  Update()
  post: d0.starts==1 (controller used pointer.Current())
  cleanup: pointer.RestoreSource()

T-D15: WithSource injects [AC-4]
  pre:  New(WithSource(fake))
  post: ctrl.Source()==fake; WithSource(nil) panics "drag: WithSource(nil)"

T-D16: release-on-start-pixel no movement [edge]
  pre:  d0{R(0,0,10,10)}, z0{R(0,0,10,10), accepts:true}
        t1: justPressed=true, pressed=true, pos=(5,5) → start + enter
        t2: justReleased=true, pressed=true, pos=(5,5) → drop-accepted
  post: d0.starts==1, d0.drags==0 (no move tick between press+release in this 2-tick sim) OR ==1 if fallthrough runs OnDrag on press tick — see Decision §3; test asserts the chosen behavior explicitly.
```

**T-D16 decision:** Per §3 fallthrough, press tick also runs move body when `active != nil && pressed`. So `OnDrag` fires once on press tick → `d0.drags==1`. Test asserts `drags==1`, `starts==1`, `z0.enters==1`, `drops==1` (release), `lastAccepted==true`.

## 7. Coverage Gate [AC-10]

- `go test -cover ./internal/engine/ui/drag` ≥ 80%.
- `go build ./internal/engine/...` clean.
- `go vet ./internal/engine/ui/drag` clean.
- No `_ = variable` in `drag.go` production code.
