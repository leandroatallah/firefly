---
name: agent-workflow
description: A Spec-Driven Development (SDD) pipeline for implementing features and improvements with TDD.
---

# Chained Agent Workflow

The pipeline is defined once, in `.agents/WORKFLOW.md`. Read that file before starting work.

It is canonical for:

- Story folder convention and lane moves (`backlog/` → `active/` → `done/`) via `scripts/story.sh`
- `PROGRESS.md` format and the `## Log` rule
- The six stages: Story Architect → Spec Engineer → Mock Generator → TDD Specialist → Feature Implementer → Workflow Gatekeeper
- `FEATURE_PLAN.md`, `USER_STORY.md`, and the `SPEC.md` / `NOTES.md` split
- When to skip ahead (known bug, coverage gap, pure refactor)

Do not restate the stages here. This file is a pointer so the skill and the pipeline cannot drift apart.
