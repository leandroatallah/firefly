# SPEC — 073-connection-platform-item

**Package:** `internal/game/entity/items` (gameitems)
**Template:** `fall_platform.go` (FallingPlatformItem)
**Detection:** poll `ActorManager.GetPlayer().State()` each `Update` (option A, no new contracts).

## 1. Files [AC-1, AC-2]

- NEW `internal/game/entity/items/connection_platform.go`
- NEW `assets/entities/items/connection_platform.json`
- NEW 4 placeholder PNGs (16x16) under `assets/images/`:
  - `connection-platform-16-idle.png`
  - `connection-platform-16-disconnecting.png`
  - `connection-platform-16-disconnected.png`
  - `connection-platform-16-connecting.png`
- EDIT `internal/game/entity/items/init_items.go`: register `ConnectionPlatformType = "CONNECTION_PLATFORM"` factory.

### JSON schema (connection_platform.json)

```json
{
  "sprites": {
    "body_rect": { "x":0, "y":0, "width":16, "height":16 },
    "assets": {
      "idle":          { "path":"assets/images/connection-platform-16-idle.png",          "collision_rect":[{"x":0,"y":0,"width":16,"height":16}] },
      "disconnecting": { "path":"assets/images/connection-platform-16-disconnecting.png", "collision_rect":[{"x":0,"y":0,"width":16,"height":16}] },
      "disconnected":  { "path":"assets/images/connection-platform-16-disconnected.png",  "collision_rect":[] },
      "connecting":    { "path":"assets/images/connection-platform-16-connecting.png",    "collision_rect":[] }
    },
    "facing_direction":0, "frame_rate":4
  },
  "stats":{}
}
```

`disconnected` / `connecting` have **empty** `collision_rect` (non-collidable). Collidability enforced in code (sec 5) because `StateCollisionManager.RefreshCollisions` no-ops for states with no registered rects.

## 2. Item State Registration [AC-3]

```go
//nolint:gochecknoglobals
var (
    DisconnectingItem items.ItemStateEnum
    DisconnectedItem  items.ItemStateEnum
    ConnectingItem    items.ItemStateEnum
)

func init() {
    DisconnectingItem = items.RegisterState("disconnecting", func(b items.BaseState) items.ItemState { return &DisconnectingItemState{BaseState: b} })
    DisconnectedItem  = items.RegisterState("disconnected",  func(b items.BaseState) items.ItemState { return &DisconnectedItemState{BaseState: b} })
    ConnectingItem    = items.RegisterState("connecting",    func(b items.BaseState) items.ItemState { return &ConnectingItemState{BaseState: b} })
}

type DisconnectingItemState struct{ items.BaseState }
type DisconnectedItemState  struct{ items.BaseState }
type ConnectingItemState    struct{ items.BaseState }
// OnStart: inherit BaseState.OnStart (resets tick). No extra behaviour.
```

## 3. Struct + Constructor [AC-1]

```go
type connectionPhase int
const (
    phaseConnected     connectionPhase = 0 // zero value = safe default
    phaseDisconnecting connectionPhase = 1
    phaseDisconnected  connectionPhase = 2
    phaseConnecting    connectionPhase = 3
)

type ConnectionPlatformItem struct {
    items.BaseItem
    prevPhase connectionPhase
}

func NewConnectionPlatformItem(ctx *app.AppContext, x, y int, id string) (*ConnectionPlatformItem, error)
```

Constructor mirrors `NewFallingPlatformItem`:
- `jsonutil.ParseSpriteAndStats[items.StatData](ctx.Assets, "assets/entities/items/connection_platform.json")`
- `stateMap := map[string]animation.SpriteState{"disconnecting":DisconnectingItem,"disconnected":DisconnectedItem,"connecting":ConnectingItem}`
- `CreateAnimatedItem`, `SetPosition(x,y)`, `SetAppContext(ctx)`, `SetOwner(p)`, `SetIsObstructive(true)`
- `SetItemBodies(p, spriteData, stateMap)`, `SetItemStats`, `p.RefreshCollisions()`
- `p.prevPhase = phaseConnected`

## 4. Phase Mapping + Update [AC-4, AC-6, AC-9, AC-10]

```go
func phaseOf(s actors.ActorStateEnum) connectionPhase {
    switch s {
    case gamestates.StateDisconnecting: return phaseDisconnecting
    case gamestates.StateDisconnected:  return phaseDisconnected
    case gamestates.StateConnecting:    return phaseConnecting
    default:                            return phaseConnected // Idle/Walking/... = connected
    }
}

func itemStateForPhase(p connectionPhase) items.ItemStateEnum {
    switch p {
    case phaseDisconnecting: return DisconnectingItem
    case phaseDisconnected:  return DisconnectedItem
    case phaseConnecting:    return ConnectingItem
    default:                 return items.Idle
    }
}

func (p *ConnectionPlatformItem) Update(space body.BodiesSpace) error {
    phase := phaseConnected
    if player, found := p.TypedAppContext().ActorManager.GetPlayer(); found {
        phase = phaseOf(player.State())
    }

    // restore + lethal: connecting -> connected (single transition frame)
    if p.prevPhase == phaseConnecting && phase == phaseConnected {
        p.lethalCheck(space)
    }

    // sync item state only on phase change (avoid resetting animation each frame)
    if phase != p.prevPhase {
        if st, err := items.NewState(p, itemStateForPhase(phase)); err == nil {
            p.SetState(st) // resets count, calls RefreshCollisions + OnStart
        }
        p.setCollidability(phase)
    }
    p.prevPhase = phase

    return p.BaseItem.Update(space)
}

func (p *ConnectionPlatformItem) ResetCount() { p.prevPhase = phaseConnected }
```

## 5. Collidability [AC-5]

```go
func (p *ConnectionPlatformItem) setCollidability(phase connectionPhase) {
    if phase == phaseConnected || phase == phaseDisconnecting {
        p.SetIsObstructive(true)
        // rects re-added by SetState -> RefreshCollisions (idle/disconnecting have rects in map)
    } else { // disconnected, connecting
        p.SetIsObstructive(false)
        p.ClearCollisions() // explicit: RefreshCollisions no-ops for empty-rect states
    }
}
```

Post-conditions (checkable):
- `phaseConnected|phaseDisconnecting` -> `IsObstructive()==true` AND `len(CollisionPosition())>0`.
- `phaseDisconnected|phaseConnecting` -> `IsObstructive()==false` AND `len(CollisionPosition())==0`.

## 6. Lethal Check [AC-6, AC-7, AC-8]

```go
func (p *ConnectionPlatformItem) lethalCheck(space body.BodiesSpace) {
    rect := p.Position()
    for _, b := range space.Query(rect) {
        if b.ID() == p.ID() { continue }                 // skip self
        actor, ok := b.(actors.ActorEntity)
        if !ok { continue }                              // items / non-actors skipped
        char := actor.GetCharacter()
        if char == nil { continue }
        st := char.State()
        if st == actors.Dying || st == actors.Dead || st == actors.Exiting { continue }
        char.SetNewStateFatal(actors.Dying)              // platform always wins; bypasses invulnerability
    }
}
```

Post-conditions:
- After restore frame: every alive overlapping actor's `GetCharacter().State() == actors.Dying`.
- Already-dead (`Dying|Dead|Exiting`) actors untouched.
- Platform itself never removed (`IsRemoved()==false`).
- Player among overlaps -> also dies (no faction gate, no invulnerability block).

## 7. Factory Registration [AC-1]

`init_items.go`:
```go
ConnectionPlatformType items.ItemType = "CONNECTION_PLATFORM"
// in InitItemMap:
ConnectionPlatformType: func(x, y int, id string) items.Item {
    return itemFactoryOrFatal(NewConnectionPlatformItem(ctx, x, y, id))
},
```

## 8. Red Phase Test Scenarios

Pure-logic tests (no asset files needed) -> file `connection_platform_test.go`:

```
T-P1: phaseOf maps each actor state
  pre:  -
  act:  phaseOf(gamestates.StateDisconnecting), phaseOf(StateDisconnected), phaseOf(StateConnecting), phaseOf(actors.Idle)
  post: == phaseDisconnecting, phaseDisconnected, phaseConnecting, phaseConnected

T-P2: phaseOf default for non-connection states
  pre:  -
  act:  phaseOf(actors.Walking), phaseOf(actors.Jumping)
  post: all == phaseConnected

T-P3: itemStateForPhase round-trips
  pre:  -
  act:  itemStateForPhase(phaseConnected|phaseDisconnecting|phaseDisconnected|phaseConnecting)
  post: == items.Idle, DisconnectingItem, DisconnectedItem, ConnectingItem

T-P4: restore fires only on connecting->connected
  pre:  prev=phaseConnecting
  act:  Update with player.State()==actors.Idle (connected)
  post: lethalCheck ran (overlapping mock actor State()==actors.Dying)

T-P5: no restore on connected->disconnecting
  pre:  prev=phaseConnected
  act:  Update with player.State()==gamestates.StateDisconnecting
  post: no actor killed (mock actor State()==actors.Idle), item state==DisconnectingItem

T-P6: no player found stays Idle
  pre:  ActorManager has no player
  act:  Update
  post: item State()==items.Idle, prevPhase==phaseConnected, no panic
```

Integration tests (need placeholder PNGs + JSON; use hermetic `fstest.MapFS` with 1x1 PNG bytes as `ctx.Assets`, or real assets once Implementer creates them):

```
T-I1: lethalCheck kills overlapping alive actor on restore
  pre:  platform at (100,100); killableMockActor overlapping rect, char.State()==actors.Idle; fakeSpace.Query returns [actor, platform]
  act:  prev=phaseConnecting; Update with player.State()==actors.Idle
  post: actor.GetCharacter().State()==actors.Dying; platform.IsRemoved()==false

T-I2: multiple overlapping bodies all die same frame
  pre:  two killableMockActors overlapping; fakeSpace.Query returns [a,b,platform]
  act:  restore frame
  post: both chars State()==actors.Dying

T-I3: already-dead actor untouched
  pre:  mock actor char.State()==actors.Dying
  act:  restore frame
  post: char.State() still ==actors.Dying (no double-trigger error)

T-I4: no overlap -> no death, platform restores to Idle
  pre:  fakeSpace.Query returns [] (or only platform)
  act:  restore frame
  post: no actor killed; item State()==items.Idle; IsObstructive()==true

T-I5: player overlapping dies (platform wins)
  pre:  player mock (Id "player") registered in ActorManager, overlapping; player char.State()==actors.Idle
  act:  restore frame
  post: player.GetCharacter().State()==actors.Dying

T-I6: collidability toggles per phase
  pre:  platform constructed
  act:  Update driving player through connected->disconnecting->disconnected->connecting->connected
  post: IsObstructive true,true,false,false,true across phases; CollisionPosition empty during disconnected+connecting

T-I7: ResetCount resets prev tracker
  pre:  prev=phaseConnecting
  act:  ResetCount(); Update with no player
  post: no lethal (prev==phaseConnected), State()==items.Idle

T-I8: state sync does not reset animation every frame while phase stable
  pre:  player.State()==actors.Walking (connected)
  act:  Update twice
  post: BaseItem.count incremented by BaseItem.Update (state not re-set), State()==items.Idle
```

## 9. Mock / Contract Inventory

- **No new engine contracts.** No `internal/engine/contracts/` changes. Mock Generator: SKIP.
- Package-local test mocks in `connection_platform_test.go`:
  - `fakeBodiesSpace`: implements `body.BodiesSpace`; only `Query(rect) []body.Collidable` returns preset slice; others no-op/zero. Precedent: `mockBodiesSpace` in `internal/engine/entity/actors/movement/mocks_test.go`.
  - `killableMockActor`: implements `actors.ActorEntity` by embedding `*mocks.MockActor` (provides `body.Collidable` surface) + overriding `GetCharacter() *actors.Character` to return a real `*actors.Character` built via `actors.NewCharacter(ctx, emptySpriteMap, bodyphysics.NewRect(0,0,16,16))` and `SetPosition` to overlap. Assert on the real Character's `State()`.
- Shared mock used: `internal/engine/mocks.MockActor` (for player-no-skill + non-killable player cases).
- Test fixture: hermetic `fstest.MapFS` with `assets/entities/items/connection_platform.json` + 4 PNG entries (1x1 encoded PNG bytes) set as `ctx.Assets`, OR rely on real assets created by Implementer. Prefer hermetic MapFS so Red phase does not depend on Implementer assets.

## 10. Dependencies

- `internal/engine/app` (AppContext)
- `internal/engine/contracts/animation`, `internal/engine/contracts/body`
- `internal/engine/data/jsonutil`, `internal/engine/data/schemas`
- `internal/engine/entity/items`
- `internal/engine/entity/actors` (`ActorEntity`, `Dying`, `Character`)
- `internal/game/entity/actors/states` (`gamestates.StateDisconnecting/Disconnected/Connecting`)
- `internal/engine/physics/body` (`NewRect`)
