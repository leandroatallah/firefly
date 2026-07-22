# 074-elevator-endpoint-item

**Branch:** `074-elevator-endpoint-item`
**Bounded Context:** Game Logic (`internal/game/entity/items`)

## Story

As a level designer, I want an elevator item that mirrors the player's connection state, then plays a door-open / door-close sequence and completes the scene, so that the elevator acts as a level endpoint gated by an animation and respects the disconnect system.

## Acceptance Criteria

- AC-1: New item `ElevatorItem` lives in `internal/game/entity/items`, modeled on `ConnectionPlatformItem` (JSON sprite asset, `BaseItem`, `SetOwner(self)`).
- AC-2: New JSON asset `assets/entities/items/elevator.json` defines sprite states `idle`, `disconnecting`, `disconnected`, `connecting`, `opening`, `closing` (paths under `assets/images/`, `loop: false` for `opening`/`closing`, `collision_rect` per state); placeholder path `assets/images/empty.png` used until final sprites are drawn. The item occupies a 3x3 tile footprint (48x48 px at 16 px tiles) defined on the JSON file.
- AC-3: New item states registered via `items.RegisterState`: `DisconnectingItem`, `DisconnectedItem`, `ConnectingItem`, `OpeningItem`, `ClosingItem` (plus built-in `Idle`); each delegates to `BaseState`.
- AC-4: While the elevator is `idle`, each `Update` polls `ActorManager.GetPlayer()` and mirrors the player's connection state via `player.State()` -> `disconnecting`/`disconnected`/`connecting` (same mapping as `ConnectionPlatformItem`).
- AC-5: During `disconnecting`, `disconnected`, and `connecting` the elevator is non-obstructive and the trigger column is disabled (cannot be touched); `idle` is obstructive (solid shaft).
- AC-6: Trigger zone is the elevator's third (rightmost) tile column; the trigger fires only when the elevator is `idle`, the player is connected, and the player's body overlaps that column -- exactly once.
- AC-7: On trigger the elevator locks the player: `SetImmobile(true)` (keep idle animation) and `GetCharacter().BlockMovement()` (raises `movementBlockers` -> `IsInputBlocked()` true -> `DisconnectSkill.HandleInput` early-returns, suppressing re-activation), then transitions to `opening`.
- AC-8: During `opening` and `closing` the elevator ignores the player's connection state (does not mirror); the disconnect skill stays suppressed for the whole sequence.
- AC-9: During `opening` and `closing` the elevator is non-obstructive so the locked player is not pushed out.
- AC-10: When `opening` reports `IsAnimationFinished()` the elevator starts fading the player out (alpha -> 0) and transitions to `closing`.
- AC-11: When `closing` reports `IsAnimationFinished()` the elevator fires its `OnComplete` callback once and latches single-use (no re-trigger); the player remains invisible and immobile.
- AC-12: Game-layer scene wires `ElevatorItem.OnComplete` to call `ReachEndpointGoal.Reach()` on the kit scene's goal, reusing the existing freeze + fade-audio + `completionTrigger` -> `CompleteCurrentPhase` chain (no new completion path).
- AC-13: `ResetCount`-style helper restores `idle` state, clears the latch, unblocks player movement, and restores player visibility for scene recycle.
- AC-14: Elevator is registered in `init_items.go` via the builder so it is constructible from tiled object data.

## Behavioral Edge Cases

- Player touches third column while elevator is `disconnecting`/`disconnected`/`connecting`: trigger ignored; elevator continues mirroring. It's defined on JSON file as collision_rect.
- Player touches third column while another actor already inside: first touch wins, elevator latches; second touch is a no-op (but there is only one player on this game).
- Player leaves the trigger column before `opening` finishes: once triggered, the sequence runs to completion (no cancel on exit). Player is immobile during the elevator transitions.
- No player in scene / `GetPlayer()` returns false: item stays `idle`, never transitions.
- Player uses disconnect skill while standing on `idle` elevator: elevator mirrors into connection state, becomes non-obstructive; player may fall through.
- `opening` or `closing` JSON missing `loop` field: treated as non-looping (default for one-shot door states).
- Player already immobile / movement-blocked when touching the column: elevator still triggers; `BlockMovement()` is idempotent (increments counter).
- `OnComplete` nil (scene did not wire it): `closing` end is a no-op, scene never completes via the elevator.
- Player fade alpha and movement block are reset on `ResetCount` so a recycled elevator can re-hide/re-lock the player.
- Once `opening` begins, a `toggle_connection_event` (scripted disconnect) has no effect because `IsInputBlocked()` is true.

## Dependencies

- Reuses `items.BaseItem`, `items.RegisterState`, `items.BaseState`, `IsAnimationFinished()` (existing engine item API).
- Reuses `gamestates.StateDisconnecting/StateDisconnected/StateConnecting` enums for polling `player.State()` (same as `ConnectionPlatformItem`).
- Reuses `Character.BlockMovement()` / `IsMovementBlocked()` / movement-model `IsInputBlocked()` to suppress `DisconnectSkill` (no new engine contract).
- Reuses `phases.ReachEndpointGoal.Reach()` and kit `PlatformerPhaseScene` completion chain (`OnCompletion_` -> `completionTrigger` -> `CompleteCurrentPhase`).
- Player fade requires a per-frame alpha ramp on the player's `*ebiten.DrawImageOptions` (no new engine contract; implementation detail for Spec Engineer).
