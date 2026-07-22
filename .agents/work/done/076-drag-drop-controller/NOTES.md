# NOTES — 076-drag-drop-controller

## Design Choices

- **Package-local interfaces, not `contracts/`.** `Draggable`/`DropZone` are UI-mechanic contracts, not engine-wide. Only `pointer.Source` (story 075) is reused. Keeps `contracts/` lean; avoids forcing non-UI code to depend on a UI package.
- **Append = front = highest index = topmost.** AC-4/AC-8 say "front-to-back `[]Draggable`" and "Register appends (front)". Reading "front" as visually-on-top → highest slice index → pick loops from `len-1` downward. Inverts the usual "front=idx0" convention; documented in §2 to prevent future reversals.
- **Press tick falls through to move body.** `OnDragStart` then `OnDrag(x,y)` in the same `Update()` call, so a press-and-release-on-same-pixel two-tick sequence still produces one `OnDrag`. Mirrors how the press-tick already knows the pointer pos; avoids a one-tick hover lag.
- **Release path takes precedence over press in the same tick.** Ebitengine guarantees `IsButtonJustReleased` and `IsButtonJustPressed` are mutually exclusive for a given button, but the switch is ordered release-first so a stray source that mis-flags both never starts a new drag while one is dying.
- **Unregister of active/hovered clears state, fires no callbacks.** Caller owns cleanup (AC-8 edge case wording). Auto-firing `OnDrop`/`OnDropZoneExit` would double-callback if caller also cleans up. Documented in §3 + §4.
- **`nil` source → `pointer.Current()` at call time, not at `New`.** Lets tests flip `pointer.SetSource` mid-controller-life; matches `pointer` package's swappable-source idiom.
- **`Option`/`WithSource` constructor pattern.** Mirrors engine style (e.g. `physics/skill.FromConfig`), leaves zero-value `DragController{}` usable, and centralizes the nil-source panic.

## Risks & Quirks

- **Slice removal during iteration:** `Unregister*` does a single forward loop and returns on first identity match — safe because it exits before the slice mutates further. Multiple identical identities (same pointer registered twice) only removes the first; callers should not double-register.
- **Topmost-wins is index-order, not z-field.** No explicit `z int` field; z-order is implicit in slice order. Re-ordering means unregister+re-register. Acceptable for UI; documented.
- **`Update` is not idempotent per tick.** Calling it twice in one tick fires `OnDrag`/`OnDropZone` twice (correct per-tick semantics) but will not double-start a drag (start guard + edge-triggered `JustPressed`). T-D13 locks this in.
- **No alpha hit-test.** Rect bounds only (epic decision). Cards with transparent corners will be grabbable in the corner pixels — caller's problem until a future story adds alpha.
- **`Accepts` is polled every move tick.** Cheap for boolean checks; if a future zone does expensive work in `Accepts`, it will run each tick the pointer is inside its bounds. Not optimized now; revisit if 078 needs it.
- **`OnDropZoneEnter`/`Exit` dedup is by identity, not position.** A zone that moves under a stationary pointer does not re-fire `Enter`. T-D3's out-and-back-in covers the within-tick dedup.

## Future

- [ ] Touch / multi-touch `Source` (epic parking lot).
- [ ] Alpha-pixel hit-test (epic out-of-scope).
- [ ] Explicit `z int` field on `Draggable`/`DropZone` for stable ordering without unregister churn.
- [ ] `Accepts` caching / memoization per drag if 078 demo shows hot-path cost.
- [ ] `Button` widget reuse of `pointer.Source` (story 077) — may extract a shared `Source` accessor helper.
