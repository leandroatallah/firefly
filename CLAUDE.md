# Standards

**Scope:** Entry point + context map. Standards → `.agents/constitution.md`. Testing patterns → `.agents/TESTING.md`. Pipeline → `.agents/WORKFLOW.md`. Architecture → `.agents/ARCHITECTURE_MAP.md`.

See `.agents/constitution.md` for non-negotiable project standards (language, architecture, ubiquitous language, test rules).

---

See `AGENTS.md` for coverage priorities, code style, and story management scripts.

## Context Map

Where to find persistent context across sessions:

| Need | Source |
|---|---|
| Why a design decision was made | `docs/adr/` |
| Ubiquitous language + non-negotiable standards | `.agents/constitution.md` |
| Active / backlog / done stories | `.agents/work/` |
| Historical decisions and lessons from stories `001`–`077` | `.agents/work/HISTORY.md` |
| Active epic (goal, AC, child stories) | `.agents/work/epics/[epic]/EPIC.md` |
| Cross-story sequencing (what to do next, dependencies) | `.agents/work/epics/[epic]/ROADMAP.md` |
| Epic index (what epics exist) | `.agents/work/ROADMAP.md` |
| SDD pipeline (Story → Spec → TDD → Code) | `.agents/WORKFLOW.md` |
| Testing patterns + coverage priorities | `AGENTS.md` |
| Engine internals | `internal/engine/README.md` |
| Combat system | `internal/kit/combat/README.md` |

## Claude Code Notes

- Sub-agents are defined in `.claude/agents/` (generated from `.agents/agents/` via `scripts/sync-agents.sh`).
- Skills are in `.claude/skills/` (generated from `.agents/skills/` via `scripts/sync-skills.sh`).
- Do not edit `.claude/agents/` or `.claude/skills/` directly — edit the sources in `.agents/` and re-run the sync scripts.
