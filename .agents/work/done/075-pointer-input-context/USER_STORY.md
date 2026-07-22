# 075-pointer-input-context

**Branch:** `075-pointer-input-context`

## Story

As a developer building UI mechanics (drag-and-drop, buttons, menus), I want a reusable pointer (mouse) input abstraction in the engine, so that drag/button widgets can read pointer position and button state without touching Ebitengine globals directly and stay fully unit-testable.

## Bounded Context

Member of the **`card-ui`** epic → [`epics/card-ui/EPIC.md`](../../epics/card-ui/EPIC.md).
Primary context: **Input** (`internal/engine/input/`). New sub-package: `internal/engine/input/pointer`.

## Acceptance Criteria

- AC-1: Package `internal/engine/input/pointer` exists and imports only `github.com/hajimehoshi/ebiten/v2` and stdlib; no imports of `kit` or `game`.
- AC-2: `Source` interface exposes `Position() (int, int)`, `IsButtonPressed(Button) bool`, `IsButtonJustPressed(Button) bool`, and `IsButtonJustReleased(Button) bool`.
- AC-3: `Button` type enumerates pointer buttons (`ButtonPrimary`, `ButtonSecondary`) mapping to `ebiten.MouseButtonLeft` / `ebiten.MouseButtonRight`.
- AC-4: `MouseSource` implements `Source` via `ebiten.CursorPosition` + `inpututil.IsMouseButtonJustPressed`/`JustReleased` and `ebiten.IsMouseButtonPressed`.
- AC-5: Pointer sources are swappable in tests with no GPU/`ebiten.RunGame` dependency — access to Ebitengine globals is via package-level swappable function vars (mirrors existing `input.isKeyPressed` pattern).
- AC-6: `Current Source` package-level accessor (default `MouseSource`) plus `SetSource(Source)`/`RestoreSource()` allow consumers and tests to inject a fake source without touching globals elsewhere.
- AC-7: Unit tests cover position read, per-button pressed/just-pressed/just-released (true and false paths), source swap/restore, and button-enum mapping — all deterministic, no `time.Sleep`.

## Behavioral Edge Cases

- Position is read each call; caching is the caller's responsibility, not the source's.
- `IsButtonJustPressed`/`JustReleased` semantics follow `inpututil` — true only on the single tick of the transition; calling twice in one tick must return the same value.
- `SetSource(nil)` must panic or be rejected; `SetSource` accepts only non-nil sources.
- `RestoreSource` after no prior `SetSource` restores the default `MouseSource` (no panic, no NPE).
- Test fakes drive `JustPressed`/`JustReleased` transitions explicitly; no reliance on frame counters inside `Source`.
- `Source` is not safe for concurrent use; single-threaded game-loop assumed (matches rest of engine).

## Notes

- Touch / multi-touch is **out of scope** for this story (epic parking lot).
- No visible behaviour after this story alone — verified via unit tests only. Gameplay arrives in `078-card-game-demo-scene`.