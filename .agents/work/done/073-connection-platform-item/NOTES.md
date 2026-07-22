# NOTES — 073-connection-platform-item

## Design Choices

- **Poll vs event (option A):** item polls `player.State()` each `Update` instead of subscribing to `DisconnectSkill` events. Mirrors `fall_platform.OnTouch` which already reaches into `ActorManager.GetPlayer()`. No new contracts, single-file scope. If NPCs later gain disconnect skills and need platform reactivity, refactor to a `ConnectionStateListener` contract then (YAGNI).

- **Kill via `SetNewStateFatal(actors.Dying)`, not `Hurt`/`TakeDamage`:** `Hurt` respects invulnerability (`if c.Invulnerable() { return }`). During `connecting`, `ConnectingState` has not yet finished, so the player may still be invulnerable from `DisconnectingState.OnStart` (`SetInvulnerability(true)` is cleared in `ConnectingState.OnFinish`). To guarantee AC-8 ("platform always wins — player dies too"), bypass invulnerability with `GetCharacter().SetNewStateFatal(actors.Dying)`. This forces the death state directly.

- **Lethal on `connecting -> connected` only, single frame:** matches story "lethality triggers only at the settled connected frame". Tracked via `prevPhase` so it fires once per cycle, not every frame while connected.

- **Collidability managed in code, not JSON-only:** `StateCollisionManager.RefreshCollisions` only clears+re-adds rects for states that HAVE a map entry. States with empty `collision_rect` get no entry → `RefreshCollisions` no-ops → stale rects from the previous state remain. Fix: `setCollidability` explicitly calls `ClearCollisions()` for non-collidable phases. JSON empty arrays are documentation; code is the source of truth.

- **State sync guarded by phase change:** `BaseItem.SetState` resets `count` to 0 and re-runs `OnStart` unconditionally. Calling it every frame would freeze the animation. Guard with `phase != prevPhase` so stable phases keep animating.

- **`phaseConnected = 0`:** zero-value default so a freshly constructed / reset item starts in the safe connected state without explicit init.

## Risks & Quirks

- `space.Query` returns top-level registered bodies (actors + items), not sub-collision shapes. Lethal check type-asserts `actors.ActorEntity` so items are skipped; self skipped by ID. If a future body type wraps an actor without implementing `ActorEntity`, it won't be killed — acceptable.
- `GetCharacter()` returning a zero-value `*actors.Character` (e.g. shared `mocks.MockActor`) panics on `SetNewStateFatal` (nil `StateCollisionManager`). Tests must use a real Character via `actors.NewCharacter`. Spec calls this out in mock inventory.
- `phaseOf` collapses ALL non-connection actor states (Walking, Jumping, Hurted, even Dying/Dead) into `phaseConnected`. If the player dies while a platform is mid-cycle, the platform sees `connected` and restores — harmless (no overlap lethality unless a body is on it). Edge case acceptable per story.
- Lethal check uses `p.Position()` (MovableBody bounding rect) as the query rect, not the per-state collision rect. For a 16x16 platform these coincide; for scaled/large platforms this is the body rect, which is the intended kill zone.

## Future

- [ ] NPC disconnect-skill reactivity (refactor to listener contract).
- [ ] Per-state collision_rect scaling for non-16x16 platforms.
- [ ] Configurable lethal state (Dying vs custom爆炸) per platform variant.
- [ ] VFX/telegraph on `connecting` frame to warn before restore lethality.
