# 073-connection-platform-item

**Branch:** `073-connection-platform-item`
**Bounded Context:** Game Logic (`internal/game/entity/items`)

## Story

As a level designer, I want a platform item that mirrors the player's connection state — collidable while connected, intangible while disconnected, and lethal on reconnect — so that disconnect/reconnect becomes a traversal and hazard mechanic.

## Acceptance Criteria

- AC-1: New item `ConnectionPlatformItem` lives in `internal/game/entity/items`, modeled on `FallingPlatformItem` (JSON sprite asset, `BaseItem`, obstructive, `SetOwner(self)`).
- AC-2: New JSON asset `assets/entities/items/connection_platform.json` defines sprites for four states: `idle`, `disconnecting`, `disconnected`, `connecting` (paths under `assets/images/`, `collision_rect` per state).
- AC-3: New item states registered via `items.RegisterState`: `DisconnectingState`, `DisconnectedState`, `ConnectingState` (plus built-in `Idle`).
- AC-4: Each `Update`, item polls `ActorManager.GetPlayer()` and reads `player.State()` to map to the matching item state: connected→Idle, disconnecting→Disconnecting, disconnected→Disconnected, connecting→Connecting.
- AC-5: Collidability follows player connection state: Idle and Disconnecting are collidable; Disconnected and Connecting are non-collidable (cleared `collision_rect` / obstructive flag off).
- AC-6: On detecting player transition `connecting → connected` (tracked via prev-state field), the platform restores to Idle and performs a lethal check.
- AC-7: Lethal check kills every alive actor whose collision rect overlaps the platform's collision rect at the restore frame; the platform itself is not removed.
- AC-8: The platform always wins — overlapping actors die even if the player is among them; no body can block restoration.
- AC-9: If no body overlaps at restore, the platform simply returns to Idle with no death.
- AC-10: A `ResetCount`-style helper resets the prev-state tracker when the item is recycled by the scene.

## Behavioral Edge Cases

- Player disconnects while standing on the platform: platform becomes intangible during `disconnected`, player falls through.
- Player reconnects while an enemy occupies the platform rect: enemy dies, platform restores, player (if also overlapping) dies too.
- Multiple alive bodies overlap at restore: all die in the same frame.
- Player has no disconnect skill / no player found: item stays Idle, never transitions.
- Player state cycles connected→disconnected→connected with no body on top: no deaths, platform toggles intangibility only.
- Lethal check runs only on the single `connecting → connected` transition frame, not every frame while connected.
- Platform never permanently removed — survives full connect/disconnect cycles for the level's lifetime.
- `connecting` is non-collidable so bodies may pass through during restore animation; lethality triggers only at the settled `connected` frame.

## Dependencies

- Builds on `DisconnectSkill` connection state machine (`connected → disconnecting → disconnected → connecting → connected`).
- Reuses `gamestates.StateDisconnecting/StateDisconnected/StateConnecting` enums for polling `player.State()`.
