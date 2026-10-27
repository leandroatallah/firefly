# Architecture Map

**Dependency rule:** `game` → `kit` → `engine`. No reverse imports.

---

## Contracts (`internal/engine/contracts/`)

Interfaces only — no implementations. All cross-layer dependencies go through contracts.

| Package | Key Interfaces | Implemented By |
|---|---|---|
| `contracts/body` | `Movable`, `Collidable`, `MovableCollidable`, `BodiesSpace` | `physics/body`, `physics/space` |
| `contracts/scene` | `SceneManager`, `Navigable`, `Freezable` | `engine/scene` |
| `contracts/animation` | `Animator` | `engine/render/sprites` |
| `contracts/context` | `Context` | `engine/app` |
| `contracts/vfx` | `VFX` spawners | `engine/render/vfx` |
| `contracts/sequences` | `SequencePlayer` | `engine/sequences` |
| `contracts/dialogue` | `Manager`, `BackdropManager`, `DialogueLine` | `kit/ui/speech` |
| `contracts/combat` | `Damageable`, `CombatRequest`, `ProjectileManager`, `Weapon`, `Inventory` | `kit/combat` |
| `contracts/reward` | `RewardOffer`, `RewardKind` | `game/reward` |
| `contracts/run` | `RunState` — session state, RNG, ladder, progression | `game/run` |

---

## Engine Layer (`internal/engine/`)

Core, game-agnostic systems. Must not import `kit` or `game`.

| Package | Role |
|---|---|
| **Entities** | |
| `entity/actors` | `Character` — base actor with state machine, `StateContributor` hook (ADR-008) |
| `entity/items` | `Item` — base collectible/interactive entity |
| **Physics** | |
| `physics/body` | `Body` — owns position (x16/y16), shape, collision callbacks |
| `physics/space` | `Space` — holds bodies, resolves collisions |
| `physics/movement` | `MovementModel` — applies velocity + calls Space each tick (Platformer / TopDown) |
| `physics/skill` | `JumpSkill`, `DashSkill`, `HorizontalMovementSkill`, `ShootingSkill` |
| **Scenes & Sequences** | |
| `scene` | `SceneManager`, `FreezeController`, scene lifecycle |
| `scene/pause` | `PauseScreen` — generic pause overlay with input gating |
| `sequences` | `SequencePlayer`, scriptable commands (actor, camera, music, VFX, backdrop, pan) |
| **Input** | |
| `input` | `HorizontalAxis` — last-pressed-wins directional input, `Commands` |
| `input/pointer` | `Source` — unified pointer/mouse abstraction |
| **QTE System** (NEW) | |
| `qte` | Complete QTE framework: `Mash`, `Tap`, `Balance`, `NoteLane`, `Zone`, `Travel`, `Alternating` |
| **UI Components** (NEW) | |
| `ui/layout` | `CenterRow` — flexbox-inspired layout helpers |
| `ui/tooltip` | `Tooltip` — hover-driven and manual tooltips |
| `ui/labeledbutton` | Configurable button with label overlay |
| `ui/actionmenu` | Reusable action selection overlay |
| `ui/overlayutil` | `Base` — shared overlay state and dimming |
| `ui/button` | `Button` — pointer-driven widget with armed-press model |
| `ui/menu` | `Menu` — vertical list menu with keyboard navigation |
| `ui/speech` | `Speech` interface — dialogue box abstraction |
| `ui/drag` | Drag-and-drop widget |
| `ui/hud` | HUD rendering helpers |
| `ui/debugoverlay` | Debug flag toggle overlay |
| `ui/phaseoverlay` | Phase progress overlay |
| `ui/actorinspector` | Runtime actor state inspector |
| **Rendering** | |
| `render/camera` | Camera, bounds clamping, zoom, shake |
| `render/sprites` | Sprite animation, factory |
| `render/tilemap` | Tilemap rendering, collision |
| `render/particles` | Particle system |
| `render/vfx` | `FadeOverlay`, `SolidColor`, `Vignette`, `Aura`, `Dither`, `DitherReveal`, `HorizontalLines`, `RoundedRect` |
| `render/vfx/text` | `FloatingText` manager |
| `render/skin` | Actor skin/appearance management |
| `render/screenutil` | Screen flash, utils |
| `render/draworder` | Z-order sorting |
| **Window & Presentation** (NEW) | |
| `window` | Integer scaling presets, monitor-aware bounds, `CycleScale()` |
| `app/finalscreen` | `DrawFinalScreen` — integer-fit fullscreen presenter |
| **Data & Config** | |
| `data/i18n` | `I18nManager` — loads `assets/lang/{langCode}.json`, provides `T(key, args...)` |
| `data/config` | `AppConfig` — global settings (physics, resolution, audio, debug flags) |
| `data/schemas` | JSON schemas for actors, items, skills, encounters |
| `data/datamanager` | Asset loading, caching |
| **Audio** | |
| `audio` | `AudioManager` — music, SFX, volume control, seamless looping |
| **Utilities** | |
| `utils/fp16` | Fixed-point 16.16 arithmetic |
| `utils/timing` | Frame-based timing helpers |
| **Rewards** (NEW) | |
| `reward` | Reward selection UI/logic |
| **App** | |
| `app` | `Game` (ebiten.Game), `AppContext`, slow-mo, fast-forward, sequence skip (F7) |
| **Mocks** | |
| `mocks` | Shared test mocks for contracts |

---

## Kit Layer (`internal/kit/`)

Genre-reusable concrete implementations. Imports `engine`, must not import `game`.

| Package | Role |
|---|---|
| **Skills** | |
| `kit/skills` | Concrete skill implementations wrapping `engine/physics/skill` |
| `kit/skills` (NEW) | `ClickToMoveSkill` — point-and-click movement |
| **Combat** | |
| `kit/combat/weapon` | `ProjectileWeapon`, `EnemyShooting` |
| `kit/combat/projectile` | Projectile lifecycle, faction-gated damage |
| `kit/combat/inventory` | Weapon switch/add/ammo tracking |
| `kit/combat/melee` | `melee.State`, melee controller, combo steps |
| **Actors** | |
| `kit/actors/platformer` | `PlatformerCharacter` — trait composition for platformer actors |
| `kit/actors/beatemup` | Beat'em up character traits |
| **States** | |
| `kit/states` | `IdleSubState[E,I]`, `GroundedState`, and other genre-reusable states |
| **UI** | |
| `kit/ui/speech` | `speech.Manager` — dialogue implementation with portraits, choices |
| **Scenes** | |
| `kit/scenes/phases/platformer` | Platformer phase scene with pause, dialogue, sequence integration |
| `kit/scenes/phases/beatemup` | Beat'em up phase scene |
| `kit/scenes/phases/pausemenu` (NEW) | Reusable pause menu with hover/click interaction |
| **Rendering** | |
| `kit/render/shadow` | Oval shadow rendering with caching |
| **Deckbuilder** (NEW) | |
| `kit/deckbuilder` | `Offer3[T]` — generic drafting/offer mechanics |

---

## Game Layer (`internal/game/`)

Project-specific code. Wires kit + engine to art, levels, and rules.

| Package | Role |
|---|---|
| `game/entity/actors/player` | Game-specific player character |
| `game/entity/actors/enemies` | Game-specific enemy actors |
| `game/entity/actors/states` | Game-specific state machines |
| `game/scenes/phases` | Game-specific phase scenes |
| `game/app/setup` | Wires all systems, registers scenes |

---

## New Features (Synced from karate-boomer)

### QTE System
Complete quick-time-event framework with 7 controller types:
- **Mash** — Button mashing with cadence scoring
- **Tap** — Timing-based single taps with judgment zones
- **Balance** — Left/right steering with drift
- **NoteLane** — Scrolling rhythm game notes
- **Zone** — Sweep bar with pass/miss tracking
- **Travel** — Position-based progress
- **Alternating** — Two-button alternating presses

### Window Management
- `window.MaxScale()` — Calculates largest integer scale fitting monitor
- `window.CycleScale()` — Cycles through valid presets
- Integer-fit fullscreen presenter (Celeste rule: never fractional scaling)

### UI Toolkit
- **Layout** — Flexbox-inspired `CenterRow` positioning
- **Tooltip** — Hover-driven tooltips with fixed/follow modes
- **LabeledButton** — Parameterized button with label
- **ActionMenu** — Action selection overlay
- **OverlayUtil** — Shared overlay base with dimming

### Rendering Enhancements
- **Dither** — Checkerboard patterns and reveals
- **HorizontalLines** — Scanline/raster effects
- **RoundedRect** — Rounded rectangle primitives
- **Skin** — Actor appearance/palette management
- **Camera** — Bounds clamping for tilemap-constrained cameras

### Sequence Commands
- **Backdrop** — PSI-V style dialogue backdrops (fade-in/out)
- **CameraPan** — Smooth camera panning with easing
- **Portrait** — Portrait management for dialogue

### Contracts
- **reward** — Generic reward system (`RewardKind`, `RewardOffer`)
- **run** — Session state interface (seeded RNG, ladder, progression)
- **dialogue** — Enhanced with `DialogueLine`, portraits, choices

### Deckbuilder
- `Offer3[T Item]` — Type-safe offer sampling with deduplication

---

## Dataflow (one frame)

```
[Input]
  → HorizontalAxis / button state / pointer
  → Actor.Update()
      → StateContributors polled (skill-driven states)
      → handleState() → state transition
      → MovementModel.Update()
          → Body velocity applied
          → Space.ResolveCollisions()
              → OnTouch / OnBlock callbacks
  → Sequences.Update() (scripted events)
  → QTE.Update() (if active)
  → UI.Update() (tooltips, menus, overlays)
  → Scene.Draw()
      → Camera transform
      → Sprites / Tilemap / VFX / Particles
      → UI overlays
  → DrawFinalScreen (integer-fit presenter)
```

---

## Testing

**72 packages with passing tests** covering:
- QTE controllers (mash, tap, balance, note lanes, zones)
- UI components (tooltip, button, menu, layout)
- Window management and scaling
- VFX effects (dither, fade, vignette)
- Sequence commands and player
- Deckbuilder sampling
- Camera bounds clamping
- Render target reuse
- Audio looping
- All existing engine/kit functionality
