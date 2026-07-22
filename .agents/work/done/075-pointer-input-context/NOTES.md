# NOTES — 075-pointer-input-context

## Design Choices

- **Source interface in `input/pointer`, not `internal/engine/contracts/`.** Constitution says contracts live in `contracts/`, but the existing input idiom (`isKeyPressed`, `CommandsReader`) keeps swappable seams package-local in `internal/engine/input`. `Source` is a boundary injectable for *consumers* (drag controller, button widget in later stories); the testable seam for `MouseSource` itself is the swappable function var, not a contract mock. Mirroring the existing precedent keeps the input context internally consistent.
- **Swappable function vars over fake `Source` for `MouseSource` tests.** `MouseSource` is pure delegation — faking the interface would test nothing (you'd assert the fake returns what the fake returns). Faking at the Ebitengine global boundary (`cursorPosition`, `isMouseButtonPressed`, etc.) verifies the actual delegation wiring without `ebiten.RunGame`.
- **LIFO stack for SetSource/RestoreSource.** Nested overrides (e.g. story 078 demo scene temporarily swaps to a frozen-input fake during a transition) need a stack, not a single-slot save. One pointer per nest level is enough; Go game loop is single-threaded so no mutex.
- **Unknown `Button` value defaults to `MouseButtonLeft`, not panic.** `Button` is a small closed enum but Go doesn't enforce it; a stray value should still produce a valid `ebiten.MouseButton`, not crash the input layer. T-P1 pins this.
- **`MouseSource{}` zero-value, stateless.** All Ebitengine state lives in the swapped package vars; the struct exists only to satisfy `Source`. No constructor needed.

## Risks & Quirks

- **`inpututil` new module dep.** Not currently in `go.mod` requires block; Feature Implementer must `go get` it. Verify it lands under `require (... github.com/hajimehoshi/ebiten/v2/inpututil ...)` — it's a sub-package of ebiten v2, version aligned automatically.
- **`inpututil.IsMouseButtonJustPressed` is per-tick, not per-call.** Calling `IsButtonJustPressed` twice in the same tick returns identical values (T-P6), but the *next* tick will read false unless the var is re-stubbed. Tests must not span ticks without re-stubbing. Deterministic inside one tick.
- **`previous []Source` global is package state.** Tests must `RestoreSource` in `defer` to avoid leaking stack entries between tests. T-P7 explicitly asserts the clean default at the start.
- **`Source` not concurrency-safe.** Documented; matches engine-wide single-thread loop assumption. If a goroutine ever needs it, wrap access — out of scope here.

## Future

- [ ] Touch / multi-touch pointer sources (epic parking lot).
- [ ] Cursor visibility / confined-cursor APIs.
- [ ] Pointer	event stream (move, scroll) for non-drag UI like tooltips.
- [ ] Gamepad-as-pointer mapping if menus ever need joystick cursor.