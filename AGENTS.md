# Agent Guidelines

**Scope:** Coverage priorities, code style, story management scripts. Testing patterns → `.agents/TESTING.md`. Pipeline stages → `.agents/WORKFLOW.md`. Standards → `.agents/constitution.md`.

## 🎯 Goal

Achieve **80%+ test coverage** across the codebase, prioritizing the engine's entity management and the game's level infrastructure. The codebase follows a three-layer architecture (`engine`, `kit`, `game`): game may import engine and kit; kit may import engine; engine must not import kit or game.

## 🔝 Priorities

Ranked by risk, not by percentage. Current figures are in the package table below.

1. **Entity state machine** (`internal/engine/entity/actors`) — `handleState` and the `StateContributor` hook (ADR-008). The most critical and most complex part of the engine.
2. **Phase scenes** (`internal/kit/scenes/phases/platformer`, `.../beatemup`) — scene lifecycle, pause/dialogue/sequence wiring, goal tracking. Lowest coverage in the codebase; the game-layer scenes are thin routers over these.
3. **Player & character logic** (`internal/game/entity/actors/player`) — `WireStateContributors`, dash/shoot contributors, input integration.
4. **Combat** (`internal/kit/combat/...`) — faction gating (`applyDamage` / `resolveDamageable`), `EnemyShooting` gate chain, inventory switch/ammo.
5. **Scene freeze & physics** (`internal/engine/scene`, `internal/engine/physics/tween`) — `FreezeController` tick/reset, `InOutSineTween` interpolation and `Done()` boundary.
6. **Sequences** (`internal/engine/sequences`) — command execution, `block_sequence`, one-time / interruptible logic.

## 🛠 Testing Strategy & Patterns

See **[`.agents/TESTING.md`](.agents/TESTING.md)** for all patterns and examples (table-driven tests, mocking, physics/fp16, scene lifecycle, headless Ebitengine, i18n).

## 📋 Feature Implementation Workflow

See **[`.agents/WORKFLOW.md`](.agents/WORKFLOW.md)** for the complete Spec-Driven Development (SDD) pipeline: Story Architect → Spec Engineer → Mock Generator → TDD Specialist → Feature Implementer → Gatekeeper. The Spec Engineer produces two files: `SPEC.md` (agent-optimized, token-efficient) and `NOTES.md` (human context: design choices, risks, future work). WORKFLOW.md is canonical — this file does not restate the stages.

## 📋 Standard Workflow for Coverage Tasks

Coverage work is a **skip-ahead** path through the SDD pipeline (`.agents/WORKFLOW.md` → "When to Skip Ahead"): start at TDD Specialist, not Story Architect.

1. **Check the board**: `bash scripts/story.sh status`, or `make dashboard` for in-progress detail.
2. **Measure**: `go test ./<package>/ -cover`, or `bash scripts/test_coverage.sh` for the whole repo.
3. **Progress**: mark `[/]` in the story's `PROGRESS.md` before starting; `[x]` when done.
4. **Gap**: read the source and list what is untested — 0% functions, uncalled error paths, uncovered branches.
5. **Test**: add cases to the package's `_test.go`, following `.agents/TESTING.md`. Cover happy paths and error/edge cases.
6. **Verify**: re-run `-cover` and confirm the package delta is positive.

## ⚠️ Precautions

- **AI Agent Skills**: Skills are located in `.claude/skills/`, `.kiro/skills/`, `.qwen/skills/`, and `.opencode/skills/` and synced from `.agents/skills/`. Modify source files in `.agents/skills/` and run `make sync-skills` or `bash scripts/sync-skills.sh` to update.
- **AI Agent Prompts**: Agent prompts are located in `.opencode/agents/` and synced from `.agents/agents/` via `bash scripts/sync-agents.sh`.
- **Never commit changes**. Do not use `git commit` or attempt to stage/commit files. The user is responsible for all version control operations.
- **No AI attribution trailers**. Do not add `Co-Authored-By` or similar trailers to commit messages.
- **Do not modify production code** unless you find a bug that makes it untestable (e.g., global state that needs to be injected).
- **Keep tests fast**. Avoid long `time.Sleep` calls; use virtual time or frame counters.
- **No Flaky Tests**. Ensure tests are deterministic.
- **No `_ = variable` Pattern**. Do not use `_ = variable` to silence unused variable warnings. Use blank identifier in parameter lists instead: `func (t *T) Method(_ Type) {}`

## Code Style: Avoid `_ = variable` Pattern

**Do NOT do this in production code:**

```go
func (t *Transition) Update() {
    _ = t.active  // Bad: clutters code
}
```

**Do this instead:**

```go
func (t *Transition) Update() {}  // Clean: just remove unused field reference
// or
func (t *Transition) Draw(_ *ebiten.Image) {}  // Use blank in param list
```

**Acceptable in tests:** Using `_ = funcCall()` to verify a function doesn't panic without checking return value.

## 🔍 Key Packages to Target

| Package | Coverage | Focus Area |
| :--- | :--- | :--- |
| `engine/entity/actors` | 69.0% | `handleState` state machine, `StateContributor` hook (ADR-008), animation logic |
| `kit/scenes/phases/platformer` | 27.0% | `PhasesScene` life cycle, pause/dialogue/sequence wiring, goal tracking |
| `kit/scenes/phases/beatemup` | 26.9% | Beat'em-up phase scene life cycle |
| `game/entity/actors/player` | 51.0% | `WireStateContributors`, dash/shoot contributors, input integration |
| `engine/sequences` | 83.3% | Command execution, `block_sequence` flag, one-time / interruptible logic |
| `engine/scene` | 71.6% | `FreezeController` tick/reset, scene transitions, tilemap initialization |
| `engine/scene/pause` | 62.8% | Pause overlay input gating |
| `engine/entity/items` | 49.5% | Item collection and state transitions |
| `kit/combat/weapon` | 75.2% | `ProjectileWeapon`, per-state spawn offsets, `EnemyShooting` gate chain |
| `kit/combat/inventory` | 51.5% | Switch/add/ammo tracking |
| `kit/combat/melee` | 59.8% | Melee controller, combo steps |
| `kit/combat/projectile` | 90.4% | Lifetime, faction-gated damage, impact / despawn VFX |
| `kit/skills` | 92.9% | `JumpSkill` jump-cut, `DashSkill` tween deceleration, `ShootingSkill` direction detection |
| `engine/skill` | 96.3% | `Set` / skill surface; maintain |
| `engine/physics/tween` | 75.0% | `InOutSineTween` interpolation values and `Done()` boundary |
| `kit/actors/platformer` | 62.7% | `PlatformerCharacter` state callbacks, movement blockers, coin tracking |
| `kit/states` | 86.2% | `IdleSubState[E,I]` transition branches; maintain as kit grows |
| `game/entity/actors/states` | 100.0% | Composite grounded sub-state machine; maintain |
| `engine/data/i18n` | 100.0% | `I18nManager.Load()` and `T()` methods; maintain |
| `game/scenes/phases` | 0.0% (no tests) | Thin router (`genres.go`, `router.go`); cover through the kit scene packages |

**Snapshot:** measured 2026-12-10 with `go test ./<pkg>/ -cover`. These numbers decay — treat the **ordering** as the priority, and re-measure before starting any coverage story.

## 🛠 Story Management Scripts

For **what to work on next** and cross-story dependencies, read the active epic's ROADMAP — see [`.agents/work/ROADMAP.md`](.agents/work/ROADMAP.md) for the epic index. Story IDs do not imply execution order. For lasting decisions and lessons from Firefly-era stories `001`–`077`, read [`.agents/work/HISTORY.md`](.agents/work/HISTORY.md).

Use these scripts to manage story lifecycle. Do **not** move folders manually.

| Script | Purpose |
| :--- | :--- |
| `bash scripts/story.sh new <id-slug>` | Create a new story in `backlog/` |
| `bash scripts/story.sh start <id-slug>` | Move story `backlog/` → `active/` (Spec Engineer) |
| `bash scripts/story.sh done <id-slug>` | Move story `active/` → `done/` (Gatekeeper) |
| `bash scripts/story.sh status` | List all stories by lane |
| `go run scripts/next-id.go` | Print the next available story ID |
| `go run scripts/kanban.go` | Generate `kanban.html` board |
