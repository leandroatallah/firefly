# SPEC — 074-elevator-endpoint-item

Elevator level endpoint. Mirrors player connection state while `idle`; on third-column touch (player connected) locks player, plays `opening`→`closing` door sequence, fades player out, fires `OnComplete` once. Scene wires `OnComplete`→`ReachEndpointGoal.Reach()`.

## 1. Contracts & Dependencies [AC-1..AC-14]

**No new contracts.** Reuses:
- `items.BaseItem`, `items.BaseState`, `items.RegisterState`, `items.NewState`, `items.Idle`, `items.ItemStateEnum` (`internal/engine/entity/items`).
- `items.Item` interface (`Update`, `IsRemoved`, `SetRemoved`).
- `actors.ActorEntity` (`GetCharacter() *Character`, `Position() image.Rectangle`, `SetImmobile(bool)`) — `internal/engine/entity/actors`.
- `actors.Manager.GetPlayer() (ActorEntity, bool)`.
- `Character.BlockMovement()` / `UnblockMovement()` / `IsMovementBlocked()` / `ImageOptions() *ebiten.DrawImageOptions`.
- `gamestates.StateDisconnecting/StateDisconnected/StateConnecting` (`internal/game/entity/actors/states`).
- `phases.ReachEndpointGoal.Reach()` (`internal/engine/scene/phases`).
- `app.AppContext`, `app.AppContextHolder` (`internal/engine/app`).
- `jsonutil.ParseSpriteAndStats[items.StatData]`, `schemas.SpriteData`.
- `ebiten.DrawImageOptions.ColorScale` (`Reset()`, `Scale(r,g,b,a float32)`).

**No Mock Generator step** — no new interfaces.

## 2. Files

| File | Action |
|---|---|
| `internal/game/entity/items/elevator.go` | NEW — `ElevatorItem`, states, constructor, `Update`, `ResetCount`, trigger/fade helpers. |
| `internal/game/entity/items/elevator_test.go` | NEW — Red Phase tests (table-driven + lifecycle). |
| `internal/game/entity/items/init_items.go` | EDIT — add `ElevatorType` const + builder entry. |
| `assets/entities/items/elevator.json` | NEW — sprite/stat asset. |
| `internal/game/scenes/phases/*.go` (game-layer scene) | EDIT — wire `ElevatorItem.OnComplete` to `goal.Reach()` (see §10). |

Package: `gameitems` (`internal/game/entity/items`).

## 3. JSON Asset [AC-2]

`assets/entities/items/elevator.json`:
```json
{
  "sprites": {
    "body_rect": { "x":0, "y":0, "width":48, "height":48 },
    "assets": {
      "idle":          { "path":"assets/images/empty.png", "collision_rect":[{"x":32,"y":0,"width":16,"height":48}] },
      "disconnecting": { "path":"assets/images/empty.png", "loop":false, "collision_rect":[] },
      "disconnected":  { "path":"assets/images/empty.png", "collision_rect":[] },
      "connecting":    { "path":"assets/images/empty.png", "loop":false, "collision_rect":[] },
      "opening":       { "path":"assets/images/empty.png", "loop":false, "collision_rect":[] },
      "closing":       { "path":"assets/images/empty.png", "loop":false, "collision_rect":[] }
    },
    "facing_direction":0, "frame_rate":9
  },
  "stats": {}
}
```
- `body_rect` 48x48 = 3x3 tile footprint.
- `idle` collision_rect = right 16px column = trigger zone that fires `OnTouch` when the player is connected and idle. The entity-level `SetIsObstructive(true)` keeps the elevator body blocking while idle; the callback then clears collisions once triggered.
- disconnecting/disconnected/connecting/opening/closing: `collision_rect:[]` (non-obstructive).
- `loop:false` on opening/closing (one-shot door states). Missing `loop` defaults non-looping (AC edge).
- Placeholder `empty.png` (1x1) for all states. **Tests use controlled multi-frame FS** (96x48 strips) for opening/closing so `IsAnimationFinished` is observable (see NOTES).

## 4. State Registration [AC-3]

```go
//nolint:gochecknoglobals
var (
    DisconnectingItem items.ItemStateEnum // reuse name from connection_platform? NO — same package, already declared. REUSE existing DisconnectingItem/DisconnectedItem/ConnectingItem.
    OpeningItem       items.ItemStateEnum
    ClosingItem       items.ItemStateEnum
)

func init() {
    // DisconnectingItem/DisconnectedItem/ConnectingItem already registered by connection_platform.go init().
    OpeningItem = items.RegisterState("opening", func(b items.BaseState) items.ItemState {
        return &OpeningItemState{BaseState: b}
    })
    ClosingItem = items.RegisterState("closing", func(b items.BaseState) items.ItemState {
        return &ClosingItemState{BaseState: b}
    })
}

type OpeningItemState struct{ items.BaseState }
type ClosingItemState struct{ items.BaseState }
```
- `OpeningItemState`/`ClosingItemState` embed `items.BaseState`, NO overrides → delegate to `BaseState` (AC-3). `BaseState.OnStart` resets tick=0; `BaseState.IsAnimationFinished` advances tick + checks `entity.IsAnimationFinished`.
- **REUSE** existing `DisconnectingItem`/`DisconnectedItem`/`ConnectingItem` (same package, registered in `connection_platform.go`). Do NOT re-register (idempotent `RegisterState` returns same enum, but avoid duplicate var decls — compile error). Only declare `OpeningItem`/`ClosingItem` as new vars.

## 5. ElevatorItem Struct & Constructor [AC-1, AC-14]

```go
type ElevatorItem struct {
    items.BaseItem
    prevPhase   connectionPhase // reuse connectionPhase type + phaseOf/itemStateForPhase from connection_platform.go
    triggered   bool
    completed   bool
    fadeAlpha   float32 // 1.0 default; ramps -> 0 during closing
    fadeStep    float32 // default 1.0/30; tests override
    OnComplete  func()  // wired by scene; nil-safe
}

func NewElevatorItem(ctx *app.AppContext, x, y int, id string) (*ElevatorItem, error)
```
Constructor mirrors `NewConnectionPlatformItem`:
1. `jsonutil.ParseSpriteAndStats[items.StatData](ctx.Assets, "assets/entities/items/elevator.json")`.
2. `stateMap := map[string]animation.SpriteState{"disconnecting":DisconnectingItem,"disconnected":DisconnectedItem,"connecting":ConnectingItem,"opening":OpeningItem,"closing":ClosingItem}`.
3. `CreateAnimatedItem(ctx.Assets, id, spriteData, stateMap)`.
4. Set position, app ctx, `SetOwner(e)`, `SetIsObstructive(true)`.
5. `SetItemBodies(e, spriteData, stateMap)`, `SetItemStats(e, statData)`, `e.RefreshCollisions()`.
6. Init `fadeAlpha=1.0`, `fadeStep=1.0/30.0`, `prevPhase=phaseConnected`.

`connectionPhase`/`phaseOf`/`itemStateForPhase` already defined in `connection_platform.go` (same package) — REUSE. `itemStateForPhase` returns `items.Idle` for `phaseConnected`, the connection enums otherwise. **No opening/closing from `itemStateForPhase`** (sequence states reached only via trigger, not mirroring).

## 6. Update State Machine [AC-4..AC-11]

```go
func (e *ElevatorItem) Update(space body.BodiesSpace) error {
    if e.triggered {
        e.updateSequence()
        return e.BaseItem.Update(space)
    }
    e.updateMirror()
    return e.BaseItem.Update(space)
}

func (e *ElevatorItem) updateSequence() {
    switch e.State() {
    case OpeningItem:
        if e.IsAnimationFinished() {
            e.fadeAlpha = 1.0
            e.transitionTo(ClosingItem)      // AC-10
            e.SetIsObstructive(false)        // AC-9
            e.ClearCollisions()
        }
    case ClosingItem:
        e.fadeAlpha -= e.fadeStep
        if e.fadeAlpha < 0 { e.fadeAlpha = 0 }
        e.applyFadeToPlayer()               // AC-10
        if e.IsAnimationFinished() {
            e.fadeAlpha = 0
            e.applyFadeToPlayer()           // guarantee invisible at completion
            if !e.completed {               // AC-11 single-use latch
                e.completed = true
                if e.OnComplete != nil { e.OnComplete() }
            }
        }
    }
}

func (e *ElevatorItem) updateMirror() {
    phase := phaseConnected
    if player, found := e.TypedAppContext().ActorManager.GetPlayer(); found {
        phase = phaseOf(player.State())     // AC-4
    }
    if phase != e.prevPhase {
        if st, err := items.NewState(e, itemStateForPhase(phase)); err == nil {
            e.SetState(st)
        }
        e.setCollidability(phase)           // AC-5
    }
    e.prevPhase = phase
}

func (e *ElevatorItem) transitionTo(s items.ItemStateEnum) {
    if st, err := items.NewState(e, s); err == nil { e.SetState(st) }
}
```

`setCollidability` (differs from connection_platform — only `phaseConnected` obstructive):
```go
func (e *ElevatorItem) setCollidability(phase connectionPhase) {
    if phase == phaseConnected {
        e.SetIsObstructive(true)
        e.RefreshCollisions()   // restores idle trigger collision_rect (right 16px column)
        return
    }
    e.SetIsObstructive(false)   // AC-5: disconnecting/disconnected/connecting non-obstructive
    e.ClearCollisions()
}
```

## 7. Trigger & Lock [AC-6, AC-7]

The elevator implements `body.Touchable.OnTouch` to detect contact with the rightmost 16px column. The engine's collision system invokes this callback whenever another body overlaps the idle collision rect.

```go
func (e *ElevatorItem) OnTouch(other body.Collidable) {
    if e.IsRemoved() || e.triggered || e.State() != items.Idle {
        return
    }

    player, found := e.TypedAppContext().ActorManager.GetPlayer()
    if !found || other.ID() != player.ID() {
        return
    }

    if phaseOf(player.State()) != phaseConnected {
        return
    }

    pos := e.Position()
    triggerColumn := image.Rect(pos.Max.X-16, pos.Min.Y, pos.Max.X, pos.Max.Y)
    if player.Position().Intersect(triggerColumn).Empty() {
        return
    }

    e.trigger(player)
}

func (e *ElevatorItem) trigger(player actors.ActorEntity) {
    e.triggered = true                       // latch single-use (AC-6 "exactly once")
    player.SetImmobile(true)                 // AC-7 keep idle anim
    if char := player.GetCharacter(); char != nil {
        char.BlockMovement()                 // AC-7 raises movementBlockers -> IsInputBlocked true -> DisconnectSkill early-return
    }
    e.transitionTo(OpeningItem)              // AC-7
    e.SetIsObstructive(false)                // AC-9
    e.ClearCollisions()
}
```

Pre: `e.State()==Idle`, `phaseOf(player.State())==phaseConnected`, `!e.triggered`, player rect intersects rightmost 16px column.
Post: `e.triggered==true`, `e.State()==OpeningItem`, `player` immobile, `player.GetCharacter().IsMovementBlocked()==true`, elevator non-obstructive.

## 8. Player Fade [AC-10, AC-11]

```go
func (e *ElevatorItem) applyFadeToPlayer() {
    player, found := e.TypedAppContext().ActorManager.GetPlayer()
    if !found { return }
    char := player.GetCharacter()
    if char == nil { return }
    opts := char.ImageOptions()
    if opts == nil { return }
    opts.ColorScale.Reset()
    opts.ColorScale.Scale(e.fadeAlpha, e.fadeAlpha, e.fadeAlpha, e.fadeAlpha)
}

func (e *ElevatorItem) FadeAlpha() float32 { return e.fadeAlpha }
```
- `Reset()`+`Scale(a,a,a,a)` sets ABSOLUTE alpha (avoids `ScaleAlpha` compounding). `Character.UpdateImageOptions` only resets `GeoM`, not `ColorScale` → fade persists across frames (AC-11 "player remains invisible").
- `FadeAlpha()` exported for deterministic tests (no GPU).

## 9. ResetCount [AC-13]

```go
func (e *ElevatorItem) ResetCount() {
    e.triggered = false
    e.completed = false
    e.fadeAlpha = 1.0
    e.prevPhase = phaseConnected
    e.transitionTo(items.Idle)
    e.SetIsObstructive(true)
    e.RefreshCollisions()
    if player, found := e.TypedAppContext().ActorManager.GetPlayer(); found {
        if char := player.GetCharacter(); char != nil {
            char.UnblockMovement()           // balances trigger's BlockMovement
        }
        player.SetImmobile(false)
        if opts := player.GetCharacter().ImageOptions(); opts != nil {
            opts.ColorScale.Reset()          // restore alpha=1
        }
    }
}
```
Pre: elevator in any state, player possibly invisible+immobile.
Post: `e.State()==Idle`, `e.triggered==false`, `e.completed==false`, `e.fadeAlpha==1.0`, `player` not immobile, `IsMovementBlocked()` decremented, player `ColorScale` identity.

## 10. Scene Wiring [AC-12]

Game-layer phase scene (the scene that constructs `ElevatorItem` from tiled object data) sets:
```go
elevator.OnComplete = func() {
    if g, ok := s.goal.(*phases.ReachEndpointGoal); ok {
        g.Reach()
    }
}
```
Reuses existing `ReachEndpointGoal.OnCompletion_` → `freezeAllActors` + `FadeOutCurrentTrack` + `completionTrigger.Enable` → `CompleteCurrentPhase`. **No new completion path.**

If scene does not wire `OnComplete` (nil) → `closing` end is no-op (AC edge).

## 11. init_items Registration [AC-14]

`init_items.go`:
```go
ElevatorType items.ItemType = "ELEVATOR"
// in InitItemMap:
ElevatorType: func(x, y int, id string) items.Item {
    return itemFactoryOrFatal(NewElevatorItem(ctx, x, y, id))
},
```

## 12. Red Phase Test Scenarios

Test FS: controlled `fstest.MapFS` with 96x48 (2-frame) PNGs for `opening`/`closing`, 48x48 for static states; JSON with `frame_rate:1` so `IsAnimationFinished` fires at tick>=2. Mock player implements `actors.ActorEntity` subset (`State()`, `Position()`, `SetImmobile()`, `GetCharacter()` returns real `*actors.Character` with `ImageOptions()`).

```
T-M1: phaseOf/itemStateForPhase reused, no new connection enums
  pre:  gamestates.StateDisconnecting
  act:  phaseOf(s); itemStateForPhase(phase)
  post: phase==phaseDisconnecting; itemStateForPhase==DisconnectingItem (existing enum)

T-C1: NewElevatorItem loads JSON, idle, obstructive, 48x48 body
  pre:  ctx.Assets has elevator.json + empty.png
  act:  NewElevatorItem(ctx, 100, 100, "e1")
  post: err==nil; State()==Idle; IsObstructive()==true; Position().Dx()==48; Position().Dy()==48

T-C2: InitItemMap includes ElevatorType
  pre:  ctx
  act:  InitItemMap(ctx)
  post: m[ElevatorType] != nil

T-U1: idle mirrors player connection state (4 transitions)
  pre:  elevator idle, player.State() set per step
  act:  Update(fakeSpace) for each: Idle->Disconnecting->Disconnected->Connecting->Idle
  post: State()=={Idle,DisconnectingItem,DisconnectedItem,ConnectingItem,Idle}; IsObstructive()=={true,false,false,false,true}

T-U2: no player -> stays idle
  pre:  ActorManager has no player
  act:  Update()
  post: State()==Idle; prevPhase==phaseConnected

T-U3: trigger fires once on third-column overlap when idle+connected
  pre:  elevator at (100,100) body 48x48; player rect=(132,140,140,148) overlaps right col [132,100,148,148]; player.State()==Idle; triggered==false
  act:  Update()
  post: triggered==true; State()==OpeningItem; player.SetImmobile called true; player.GetCharacter().IsMovementBlocked()==true; IsObstructive()==false

T-U4: trigger ignored when player in disconnecting state
  pre:  player.State()==StateDisconnecting; player overlaps right col
  act:  Update()
  post: triggered==false; State()==DisconnectingItem (mirror, not opening)

T-U5: trigger ignored when player not overlapping right column
  pre:  player rect=(40,140,56,148) left of shaft; player.State()==Idle
  act:  Update()
  post: triggered==false; State()==Idle

T-U6: second overlap after trigger is no-op (latch)
  pre:  triggered==true; State()==OpeningItem; player overlaps right col
  act:  Update()
  post: still OpeningItem (sequence branch); no second BlockMovement increment

T-S1: opening IsAnimationFinished -> transition closing + start fade
  pre:  triggered==true; State()==OpeningItem; fadeAlpha==1.0; advance 2 Updates (frame_rate=1, 2 frames)
  act:  Update() (3rd, tick reaches duration)
  post: State()==ClosingItem; IsObstructive()==false; fadeAlpha==1.0 (decrement starts next frame)

T-S2: closing ramps fadeAlpha -> 0 and applies to player ColorScale
  pre:  State()==ClosingItem; fadeAlpha==1.0; fadeStep set to 0.5 for test
  act:  Update() x2
  post: fadeAlpha==0.0; player.GetCharacter().ImageOptions().ColorScale.A (alpha)==0

T-S3: closing IsAnimationFinished -> OnComplete fires once, latch
  pre:  State()==ClosingItem; fadeAlpha==0; OnComplete=recordCall; advance to finish
  act:  Update() (finishing frame); then Update() again
  post: completed==true; OnComplete callCount==1 (not 2); State()==ClosingItem (no loop back)

T-S4: OnComplete nil -> closing end no-op, no panic
  pre:  State()==ClosingItem; OnComplete==nil
  act:  advance to finish; Update()
  post: completed==true; no panic

T-S5: opening/closing ignore player connection state (no mirror)
  pre:  triggered==true; State()==OpeningItem; player.State() toggles Disconnecting mid-sequence
  act:  Update()
  post: State() stays OpeningItem (does NOT become DisconnectingItem)

T-S6: disconnect skill suppressed during sequence (IsInputBlocked true)
  pre:  triggered==true; player.GetCharacter().IsMovementBlocked()==true
  act:  check DisconnectSkill.HandleInput path
  post: pm.IsInputBlocked()==true (movementBlockers>0) -> HandleInput early-returns (covered by existing disconnect_skill behavior; assert IsMovementBlocked only)

T-R1: ResetCount restores idle, clears latch, unblocks, restores alpha
  pre:  completed==true; State()==ClosingItem; fadeAlpha==0; player immobile + movement blocked + ColorScale alpha 0
  act:  ResetCount()
  post: State()==Idle; triggered==false; completed==false; fadeAlpha==1.0; IsObstructive()==true; player not immobile; IsMovementBlocked()==false; player ColorScale.A==1

T-R2: ResetCount then re-trigger works
  pre:  after T-R1; player overlaps right col; player.State()==Idle
  act:  Update()
  post: triggered==true; State()==OpeningItem

T-E1: player already movement-blocked on trigger -> BlockMovement idempotent (counter increments)
  pre:  player.GetCharacter().BlockMovement() called once before; player overlaps right col; State()==Idle
  act:  Update()
  post: triggered==true; IsMovementBlocked()==true (counter==2)

T-E2: opening/closing JSON missing loop field -> treated non-looping (default)
  pre:  JSON with opening/closing entries omitting "loop"
  act:  NewElevatorItem; advance opening
  post: IsAnimationFinished fires at duration (no loop) — same as loop:false
```

## 13. Mock / Contract Inventory

- `fakeBodiesSpace` — REUSE from `connection_platform_test.go` (same package).
- `playerMock` — EXTEND to satisfy `actors.ActorEntity` subset: add `GetCharacter() *actors.Character` (real `actors.NewCharacter` with `bodyphysics.NewRect`), `Position() image.Rectangle` configurable, `SetImmobile(bool)` recording. Reuse `killableMockActor` pattern.
- `actors.NewCharacter(ctx, sprites.SpriteMap, bodyphysics.NewRect(...))` for real `*Character` (exposes `BlockMovement`/`ImageOptions`).
- `actors.NewManager()` + `RegisterPrimary` for `GetPlayer()`.
- `fstest.MapFS` with PNG bytes (96x48 for opening/closing, 48x48 static) — reuse `connectionPlatformFS` encoder pattern.
- No `internal/engine/mocks` changes.
