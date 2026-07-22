# 077-ui-button-widget

**Branch:** `077-ui-button-widget`

## Story

As a developer building card-game UI mechanics, I want a reusable `Button` widget in the engine that exposes an Idle/Hover/Pressed/Disabled state machine driven by pointer input, with a configurable style and `OnClick` callback, so that a game scene can wire an End-Turn button (and other interactive UI) without re-implementing pointer plumbing or state logic.

## Bounded Context

Member of the **`card-ui`** epic → [`epics/card-ui/EPIC.md`](../../epics/card-ui/EPIC.md).
Primary context: **Input** + new **UI** sub-package `internal/engine/ui/button`.
Builds on `internal/engine/input/pointer` (story 075, done). Mirrors `internal/engine/ui/drag` (story 076, done) conventions: rect hit-test via `image.Rectangle`, `pointer.Source` injection, `nil` source → `pointer.Current()` at call time, screen-pixel `int` coordinates.

## Acceptance Criteria

- AC-1: Package `internal/engine/ui/button` exists; imports only stdlib, `image`, `internal/engine/input/pointer`, and `github.com/hajimehoshi/ebiten/v2` (Draw/color); no `kit` or `game` imports.
- AC-2: `State` enum with `StateIdle`, `StateHover`, `StatePressed`, `StateDisabled`.
- AC-3: `Style` struct with fields `BgIdle, BgHover, BgPressed, BgDisabled color.Color`, `Border color.Color`, `BorderWidth, Padding int`; zero-value `Style{}` usable (Draw applies sensible defaults for nil colors).
- AC-4: `Button` struct exposes `Bounds image.Rectangle`, `Style Style`, `OnClick func()`; holds unexported `source pointer.Source` (nil → `pointer.Current()` at call time). `New(opts ...Option) *Button` + `WithSource(pointer.Source) Option` (panics on nil: `panic("button: WithSource(nil)")`); zero-value `Button{}` usable.
- AC-5: `SetEnabled(bool)` toggles Disabled: `SetEnabled(false)` forces `StateDisabled`, clears armed state, ignores all pointer input; `SetEnabled(true)` resets to `StateIdle` (next `Update` recomputes Hover). While Disabled, no hover/press/click fires.
- AC-6: `Update()` advances the state machine one tick using rect hit-test (`pointInRect`, Min inclusive / Max exclusive): just-pressed inside & enabled → arm + `StatePressed`; not armed & pointer inside & not held → `StateHover`; not armed & pointer outside → `StateIdle`; armed & held & pointer inside → `StatePressed`; armed & held & pointer outside → `StateIdle` (disarmed, no click on later release); armed & just-released & pointer inside → fire `OnClick` once + `StateHover`; armed & just-released & pointer outside → `StateIdle` (no click).
- AC-7: `OnClick` fires exactly once per valid press→release cycle (armed inside, released inside); never fires when Disabled, when the press started outside bounds, or when released outside bounds.
- AC-8: Accessors/mutators present: `State() State`, `Bounds() image.Rectangle`, `SetBounds(image.Rectangle)`, `OnClick` setter `SetOnClick(func())`, `SetStyle(Style)`, `Enabled() bool`.
- AC-9: `Draw(dst *ebiten.Image)` renders a filled rect with the current state's bg color plus a border (`BorderWidth`/`Border`); headless-constructible (only `ebiten.NewImage`/`Fill`-style calls, no GPU/`RunGame` dependency). No font or icon rendering in the engine — the game layer composes text/icon via a wrapper around `*ui.Button`.
- AC-10: Unit tests cover: idle→hover→pressed→click→hover cycle; press-outside-no-click; press-inside-drag-out-release-out-no-click; press-inside-drag-out-release-in-no-click (disarmed); disabled-blocks-hover-press-click; disable-mid-press-clears-armed-no-click; re-enable→Idle-then-Hover; `OnClick` fires exactly once (no double-fire on double-`Update` same tick); bounds hit-test edge (Min inclusive, Max exclusive); `WithSource(nil)` panics; `OnClick == nil` no panic — all via a package-local fake `pointer.Source`, no `ebiten.RunGame`, no `time.Sleep`.
- AC-11: New package meets 80%+ coverage; `go build ./internal/engine/...` and `go vet ./internal/engine/ui/button` clean; no `_ = variable` in production code.

## Behavioral Edge Cases

- Press starts outside bounds → never arms; dragging inside while held → `StateHover` (not Pressed); release inside → no click.
- Press inside, drag outside while held → disarmed, `StateIdle`; drag back inside while still held → `StateHover` (no re-arm without a fresh `IsButtonJustPressed`); release inside → no click.
- Release on the same pixel as the press inside → click fires (armed inside, released inside).
- `SetEnabled(false)` called mid-press while armed → `StateDisabled`, armed cleared, no click on later release.
- `SetEnabled(true)` while pointer is inside → `StateIdle` immediately, `StateHover` on next `Update`.
- Disabled button ignores all pointer events; `Bounds()` still reported for layout.
- `OnClick == nil` at release → no panic (fire is nil-guarded).
- `WithSource(nil)` → `panic("button: WithSource(nil)")`.
- Zero-value `Button{}` usable: `source == nil` → `pointer.Current()`; `Style{}` → Draw applies defaults.
- Point on `Max.X` / `Max.Y` edge → outside (rect half-open, matches drag/pointer convention).
- `Update` called twice in one tick: first call arms + fires on release; second call sees `IsButtonJustReleased` true but armed already cleared → no double-fire; idempotent.
- Single-threaded game loop; no mutex (matches rest of engine).
- Coordinates are screen-pixel `int`; no fp16 (epic decision — fp16 is physics-body only).

## Notes

- No visible behaviour after this story alone — verified via unit tests. Card/Hand/Board gameplay and the End-Turn button wiring arrive in `078-card-game-demo-scene`.
- Out of scope: font/icon rendering (engine `Button` = state + geometry + color; game composes text/icon via wrapper), touch / multi-touch (epic parking lot), state-transition animations/tweens.
