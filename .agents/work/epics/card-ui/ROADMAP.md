# Roadmap

Cross-story sequencing. **Story IDs do not imply execution order — read this file for current priority.**

Update this file when a story moves to `active/` or `done/`, or when sequencing changes.

---

## Active Sequence

_(`076-drag-drop-controller` done. `077-ui-button-widget` unblocked; pick next. `078` blocked on 077.)_

---

## Dependencies

```
075-pointer-input-context (done)
  ├─ 076-drag-drop-controller (done)
  └─ 077-ui-button-widget (backlog)      ← unblocked
        └─ 078-card-game-demo-scene (depends on 076 + 077) (backlog)
```

---

## Parking Lot

Future stories not yet written. One line each.

- Touch / multi-touch pointer sources — additive extension to `input/pointer`.
- Deck, draw pile, mana-cost pay, card combat — separate epic if pursued.

---

## Recently Completed

- `076-drag-drop-controller` (2026-07-08) — `ui/drag` `DragController` + `Draggable`/`DropZone` contracts, rect hit-test, front-to-back z-order (highest idx = topmost), release→press→fallthrough→move Update algorithm. Package-local fakes; 100% statement coverage.
- `075-pointer-input-context` (2026-07-06) — `input/pointer` Source interface + `MouseSource` + swappable-var test seam. 100% statement coverage. Spec note: `inpututil` is sub-pkg of `ebiten/v2` (no go.mod change needed).