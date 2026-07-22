# 076-drag-drop-controller

**Branch:** `076-drag-drop-controller`

## Story

As a developer building card-game UI mechanics, I want a reusable drag-and-drop controller in the engine that drives `Draggable` objects into `DropZone`s using rect hit-testing and front-to-back z-order, so that a game scene can wire cards and board zones without re-implementing pointer plumbing or hit-tests.

## Bounded Context

Member of the **`card-ui`** epic → [`epics/card-ui/EPIC.md`](../../epics/card-ui/EPIC.md).
Primary context: **Input** + new **UI** sub-package `internal/engine/ui/drag`.
Builds on `internal/engine/input/pointer` (story 075, done).

## Acceptance Criteria

- AC-1: Package `internal/engine/ui/drag` exists; imports only stdlib, `image`, and `internal/engine/input/pointer`; no `kit` or `game` imports.
- AC-2: `Draggable` interface exposes `Bounds() image.Rectangle`, `OnDragStart()`, `OnDrag(x, y int)`, `OnDrop(x, y int, accepted bool)`.
- AC-3: `DropZone` interface exposes `Bounds() image.Rectangle`, `Accepts(Draggable) bool`, `OnDropZoneEnter(Draggable)`, `OnDropZone(Draggable, x, y int)`, `OnDropZoneExit(Draggable)`.
- AC-4: `DragController` holds front-to-back `[]Draggable` and `[]DropZone` (highest slice index = topmost) plus a `pointer.Source` field; `nil` source falls back to `pointer.Current()`.
- AC-5: On `IsButtonJustPressed(ButtonPrimary)` with no active draggable, controller picks the topmost draggable whose `Bounds` contains the pointer, calls `OnDragStart`, sets it active; press outside all bounds starts nothing.
- AC-6: While active and primary held (`IsButtonPressed`), controller calls `OnDrag(x, y)` each tick, recomputes the hovered zone (topmost zone whose `Bounds` contains pointer and `Accepts(active)`), fires `OnDropZoneEnter`/`OnDropZoneExit` only on zone transitions and `OnDropZone` each tick a zone stays hovered.
- AC-7: On `IsButtonJustReleased(ButtonPrimary)` with active draggable, controller resolves the drop: if hovered zone exists and `Accepts(active)`, call `OnDropZone(active, x, y)` then `OnDropZoneExit(active)` and `OnDrop(x, y, true)`; otherwise `OnDrop(x, y, false)`; then clear active.
- AC-8: `RegisterDraggable`/`RegisterDropZone` append (front); `UnregisterDraggable`/`UnregisterDropZone` remove by identity; nil args panic (`panic("drag: RegisterDraggable(nil)")` / `RegisterDropZone(nil)`); unknown-id unregister is a no-op.
- AC-9: Unit tests cover: topmost-wins pick, miss = no drag, drag-move + enter/exit/over-zone transitions, drop-accepted, drop-rejected (non-accepting zone), drop outside any zone, unregister-active mid-drag, multi-zone z-order, `Accepts=false` skip — all via a package-local fake `pointer.Source`, no `ebiten.RunGame`, no `time.Sleep`.
- AC-10: New package meets 80%+ coverage; `go build ./internal/engine/...` and `go vet` clean; no `_ = variable` in production code.

## Behavioral Edge Cases

- Press outside every draggable bounds → no active draggable, no callbacks fired.
- Press on overlapping draggables → topmost (highest index) wins; lower ones never receive `OnDragStart`.
- Release on the start pixel with no movement → still fires `OnDragStart` + `OnDrop(pos, accepted)` with hovered zone resolved at release position.
- Drag out of a zone then back in within one tick → `Enter`/`Exit` fire exactly once each (transitions deduplicated by identity, not by position).
- `Accepts(active) == false` → zone skipped entirely; no `OnDropZoneEnter` even when pointer is inside its `Bounds`.
- Two overlapping accepting zones → topmost (highest index) hovered; lower one never receives `Enter` while obscured.
- `UnregisterDraggable` called with the active draggable mid-drag → active cleared; no further callbacks this drag (caller owns cleanup).
- `UnregisterDropZone` for the hovered zone mid-drag → hovered cleared; `OnDropZoneExit` NOT auto-fired (caller removed it).
- `RegisterDraggable(nil)` / `RegisterDropZone(nil)` panic.
- `Unregister*` for absent identity → no-op, no panic.
- `Update` called twice in one tick → second call sees held button, never starts a second drag (`active != nil` start guard).
- Single-threaded game loop; no mutex (matches rest of engine).
- Coordinates are screen-pixel `int`; no fp16 (epic decision — fp16 is physics-body only).

## Notes

- No visible behaviour after this story alone — verified via unit tests only. Card/Hand/Board gameplay arrives in `078-card-game-demo-scene`; the `Button` widget is `077-ui-button-widget`.
- Out of scope: touch / multi-touch (epic parking lot), alpha-pixel hit-test (epic decision: rect bounds only), deck/mana/combat (separate epic).
