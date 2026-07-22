# NOTES — 074-elevator-endpoint-item

## Design Choices

- **Reuse connection enums + `phaseOf`/`itemStateForPhase`/`connectionPhase`** from `connection_platform.go` (same package). Only `OpeningItem`/`ClosingItem` are new registrations. Re-registering `disconnecting` etc. would collide var decls; `RegisterState` is idempotent on name but duplicate `var` blocks won't compile.
- **Idle collision_rect = right 16px column; trigger uses `OnTouch`.** The Feature Implementer refactored from a manual per-frame overlap check in `updateMirror` to the engine's collision-callback pattern (matching `fall_platform.go`/`item_power_base.go`). The idle rect is the trigger zone; `SetIsObstructive(true)` keeps the elevator body blocking while idle, and `OnTouch` clears collisions immediately upon trigger so the locked player is not pushed out. This differs from the original SPEC sketch that put the solid shaft in the left two columns and the trigger zone outside the collision rect.
- **`setCollidability` differs from `ConnectionPlatformItem`**: only `phaseConnected` is obstructive. `ConnectionPlatformItem` keeps obstructive during `disconnecting`; the elevator must be non-obstructive during all three connection states (AC-5) so the trigger column is disabled and the player may fall through.
- **Fade uses `ColorScale.Reset()`+`Scale(a,a,a,a)` (absolute), not `ScaleAlpha` (relative).** `Character.UpdateImageOptions` resets only `GeoM`, never `ColorScale`, so a set alpha persists across frames — satisfying AC-11 "player remains invisible" without per-frame re-application. `ResetCount` restores identity via `Reset()`.
- **`triggered` bool is the single-use latch**, checked at top of `Update` to branch into the sequence path. `completed` bool guards `OnComplete` from double-firing if `closing` `IsAnimationFinished` reports true on multiple trailing frames (loop:false stops the sprite, but `IsAnimationFinished` keeps returning true once tick≥duration).
- **No new engine contract.** Player lock reuses `SetImmobile` + `Character.BlockMovement` → `IsMovementBlocked` → `PlatformMovementModel.IsInputBlocked` → `DisconnectSkill.HandleInput` early-return (existing chain, AC-7/AC-8). Fade reuses `Character.ImageOptions()` (already public).
- **Shipped JSON uses `empty.png` (1x1) for all states per AC-2.** With a 48x48 body, `frameCount = 1/48 = 0` → `IsAnimationFinished` true on first check, so the shipped placeholder sequence is effectively instant. Tests use controlled 96x48 (2-frame) FS + `frame_rate:1` to verify the real transition logic. Real door art must be multi-frame strips ≥96px wide for visible animation.

## Risks & Quirks

- **`IsAnimationFinished` advances the state tick on every call** (`BaseState.IsAnimationFinished` does `s.tick++`). The elevator MUST call `e.IsAnimationFinished()` exactly once per `Update` in `opening`/`closing`. Calling twice doubles tick speed; never calling it freezes the sequence.
- **`SetState` resets `b.count=0` and calls `OnStart` (tick=0).** Sequence states rely on this fresh start. Don't set `triggered`/`completed` in `OnStart` — they're managed in `Update`.
- **`BlockMovement`/`UnblockMovement` are a counter pair.** Trigger increments once; `ResetCount` decrements once. If the scene also blocks (e.g. `phase.BlockPlayerMovement`), that's a separate balanced pair — don't reset to 0 blindly. `UnblockMovement` clamps at 0 (no negative).
- **`SetImmobile` is a bool, not a counter.** `ResetCount` sets `false` unconditionally — acceptable since the elevator owns the only immobile-set during the sequence, but if a scripted event also set immobile, `ResetCount` would clear it. Single-player elevator scope makes this fine.
- **Player overlap test uses `Position()` (body rect) intersect with right 16px column.** If the player body is wider than 16px it still overlaps correctly (intersection non-empty). Edge: player exactly flush at `Max.X-16` boundary yields zero-width intersect → `Empty()` true → no trigger; player must be 1px inside the column.
- **`OnComplete` fires on the frame `closing` finishes, then `completed` latches.** The scene's `Reach()` → `OnCompletion_` triggers freeze+fade-audio+`completionTrigger` (1s delay) → `CompleteCurrentPhase`. The 1s delay means the player stays invisible+immobile through the fade; `ResetCount` is only for scene recycle (not normal flow).

## Future

- [ ] Real multi-frame door sprites for `opening`/`closing` (replace `empty.png`).
- [ ] `ElevatorConfig` (fade duration, trigger column width) externalized to JSON stats.
- [ ] Multi-player trigger arbitration (currently single-player assumed; first-touch wins).
- [ ] SFX hooks on opening start / closing complete.
- [ ] Reconnect during sequence (currently fully suppressed; design may want abort path).
