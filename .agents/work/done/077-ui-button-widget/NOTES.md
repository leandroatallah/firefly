# NOTES — 077-ui-button-widget

## Design Choices

- **Disarm-on-leave flagged, not just visual.** When armed pointer leaves bounds while held, we clear `armed=false` immediately (not just set `StateIdle`). This makes the re-enter-while-held case fall through to the not-armed body → `StateHover` (not Pressed), and ensures release-inside cannot fire (release path gates on `armed`). Matches AC-6 edge "drag back inside → Hover, release inside → no click". Without clearing `armed` we'd re-press on re-entry.
- **Release-path precedence over press.** Mirrors drag package (076): if both `IsButtonJustPressed` and `IsButtonJustReleased` are true in one tick (edge case), release wins. Prevents stuck-armed state.
- **`enabled` default true.** Go zero-value `bool` is false, so `New` explicitly sets `enabled=true`. A bare `var b Button` has `enabled==false` → would be Disabled. Acceptable: the spec says zero-value `Button{}` usable, but usability requires either `New` or a `SetEnabled(true)` first. Documented tradeoff vs. storing enabled as inverted `disabled` field (cleaner zero-value but worse readability). Chose explicit `enabled`.
- **No front-to-back ordering.** Unlike drag (topmost-wins), a Button is a single widget. `Bounds` is the only hit-rect. Sibling overlap/ordering is the scene's concern.
- **Padding reserved, unused.** Field exists per AC-3 for future text wrapping by the game-layer wrapper. Engine Draw ignores it (no text). Not a bug — pre-allocated API surface.

## Risks & Quirks

- **Double-Update in one real frame.** A scene may call `Update()` twice per tick (e.g., once in scene-update, once in a parent container). Spec requires idempotency: release-arm-counter clears armed before second call, so `OnClick` fires once. Tests must cover this (T-08).
- **`SetEnabled(true)` while pointer inside shows Idle for one tick.** SetEnabled sets `StateIdle` synchronously; Hover only appears on next `Update`. This is intentional (AC-5 edge) — `SetEnabled` must not read pointer state (it's a mutator, not an update). Test T-07.
- **`Style{}` nil colors.** Draw must not panic on nil `color.Color`. Apply per-state default (e.g., `color.White` for idle, opaque grey for disabled). Tests don't assert exact pixels (headless ebiten Draw has no GPU), but `Draw` must be callable.
- **`pointer.Current()` global coupling.** Zero-value `Button{}` reads `pointer.Current()` at call time. Tests must use `pointer.SetSource(fs)` + `defer pointer.RestoreSource()` to inject, mirroring drag test setup. Don't override `ebiten.CursorPosition` — use the real pointer package stack.
- **State held vs. justPressed independence.** `IsButtonJustPressed` is true only on the press edge; `IsButtonPressed` is true throughout the hold. Our press-path requires BOTH (`justP && held`) to avoid spurious arm when inpututil misses the edge. Drag package relies on justP alone; button is stricter because mis-arming = phantom click.

## Future

- [ ] Touch / multi-touch support (epic parking lot).
- [ ] State transition tweens (Hover→Pressed color lerp).
- [ ] Text/icon composition wrapper in game layer (story 078).
- [ ] Repeating / hold-to-fire mode (auto-OnClick while held).
- [ ] Keyboard focus + Enter-to-activate accessibility.

## Playtest

**Standalone:** No — engine widget with no scene wiring. End-Turn button visible behaviour arrives in `078-card-game-demo-scene`. Verified via unit tests only until then.