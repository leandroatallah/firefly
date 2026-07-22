# Epic: Card UI

## Goal

Provide reusable drag-and-drop and interactive widget primitives in the engine, plus a minimal playable card-game demo scene, sufficient to build card-game mechanics in the style of Legends of Runeterra or Slay the Spire.

Coordinate + interaction model: UI drag operates in **screen-pixel `int`** coordinates (not fp16 — fp16 is physics-body only). Hit testing is **rect bounds** via `image.Rectangle`. Pointer support is **mouse-only** in this epic; touch is additive later.

## Layering

| Concern | Package |
|---|---|
| Pointer input abstraction | `internal/engine/input/pointer` |
| Drag controller + draggable/drop-zone contracts | `internal/engine/ui/drag` |
| Button widget | `internal/engine/ui/button` |
| Card game demo scene | `internal/game/scenes/cards` |

Game-specific UI variants (e.g. themed card buttons) are built by **composition**: engine `Button` carries generic state + style config fields (bg color, border, padding, font, icon); game wraps `*ui.Button` and feeds a style preset or per-instance config. Theme = data, not an engine fork.

## Acceptance Criteria

- Pointer (mouse) input is abstracted behind an injectable `Source` interface, swappable in tests without GPU calls.
- A `DragController` drives `Draggable` objects into `DropZone`s using rect hit-testing and front-to-back z-order, with no `ebiten.RunGame` in unit tests.
- A `Button` widget exposes an Idle/Hover/Pressed/Disabled state machine driven by pointer input, with a configurable style and `OnClick` callback.
- A demo scene (`game/scenes/cards`) lets the player drag a `Card` from a `Hand` onto a `Board` drop zone, and click an End-Turn button to clear the board or reshuffle the hand.
- All new packages meet the 80% coverage gate; regression suite stays green.

## Child Stories

| Story | Status | Notes |
|---|---|---|
| `075-pointer-input-context` | done | `input/pointer` — Source interface + mouse impl + test hook, 100% coverage |
| `076-drag-drop-controller` | done | `ui/drag` — Draggable / DropZone / DragController (rect hit-test), 100% coverage |
| `077-ui-button-widget` | backlog | `ui/button` — pointer-driven Idle/Hover/Pressed/Disabled state machine |
| `078-card-game-demo-scene` | backlog | `game/scenes/cards` — Hand, Card, Board drop zone, End-Turn button |

## Out of Scope

- Touch / multi-touch input
- Deck, draw pile, mana cost, or combat resolution
- Pixel-accurate alpha hit-testing
- A/B testing framework