# Plan to execution

How Meld turns an idea into shipped code without losing the thread. Every non-trivial change follows this loop. The rules are deliberately small: one status owner, one design owner, one verification gate.

## Three documents, one job each

| File | Answers | Never does |
| :--- | :--- | :--- |
| `BLUEPRINT.md` | Why. Product scope, locked decisions, Phase 1/2 boundary, risks. | Track day-to-day progress. |
| `docs/ROADMAP.md` | What and when. Current status, packages, gates, remaining gaps. | Explain design or hold long decisions. |
| `docs/plans/*` | How and why for one effort. Design, decisions, phases, acceptance criteria. | Duplicate roadmap status. |

Commit history and PRs are the fourth record: what actually happened. A commit should match one plan phase or one roadmap package.

## When a plan is required

| Work | Required artifact |
| :--- | :--- |
| Typo, one-line fix, dependency bump | None; normal branch and commit. |
| A package already listed in `ROADMAP.md` | Roadmap block with Files and Done when. A plan only if the package hides design work. |
| New engine/API surface, schema or data migration, multi-file refactor, more than one session | Plan in `docs/plans/ongoing/` plus a roadmap line. |
| Research with no code yet | Findings section in a plan, or an update to `docs/RESEARCH.md` if pinned facts change. |
| Phase 2 item | Plan plus an explicit scope override; Phase 2 stays deferred until the maintainer says otherwise. |

If the work needs a decision the code cannot answer, it needs a plan.

## Lifecycle

### 1. Research

- Verify library behavior against the pinned version and current docs; record the version and the date.
- Read the current code paths that will change. Name them by file.
- Write findings into the plan's Context section. Do not write code yet.

Exit: every claim in the plan can be traced to the code, a pinned doc, or a dated source.

### 2. Plan

- Create `docs/plans/ongoing/<outcome>.md` from the template below.
- Fill Goal, Decisions (with the rejected alternative), Non-goals, Context, Design, Phases, Acceptance criteria, and Risks.
- Add one line to `ROADMAP.md` Current status: topic, state, and a link to the plan.
- Keep the plan proportional: 60-150 lines is normal; a one-package change does not need a design essay.

Exit: another session could execute the plan without asking what was meant.

### 3. Approve

- Maintainer confirms scope and the decisions table. Phase 2 needs an explicit override.
- Record the approval and the start condition in the roadmap line. Keep the status `planned` if execution is deliberately queued; set `active` on the first phase commit.
- Do not start coding before this for new surfaces or scope changes.

Exit: roadmap line says the plan is approved and when it starts; status is `planned` or `active` accordingly.

### 4. Execute

- One phase per session and per commit. Keep work-in-progress at one phase.
- Run the phase's verify command before ticking its box.
- Record the result under the phase: automated checks passed, or which manual checks remain.
- Keep the roadmap Current status in sync when the plan's state changes.
- If scope moves, update Decisions and Roadmap in the same commit, then stop for approval.

Exit: every phase box is ticked, or the remaining phases are explicitly blocked.

### 5. Verify

- Walk the acceptance criteria one by one.
- Run the full set from `AGENTS.md`: `go test ./...`, `cargo check`, `vue-tsc --noEmit`, plus the secret/path grep.
- List manual checks that were not run. Do not mark them as passed.

Exit: every acceptance criterion passes or is listed as manual with a reason.

### 6. Close

- Set the status line to `done · Opened <date> · Closed <date>` and add a one-line outcome.
- Move the file to `docs/plans/done/`.
- Update the roadmap package checkbox and Current status; fix the plan link path.
- Update the owning docs from the map below.
- If the outcome changes a pinned version or platform fact, update `docs/RESEARCH.md`.

Exit: no stale links, no unchecked boxes for finished work, docs describe the shipped state.

### 7. Drop

- If the effort is abandoned, set status `dropped`, write one sentence why, and move it to `done/`.
- Remove or reword the roadmap line so deferred work is not implied.

## Status vocabulary

| Status | Meaning |
| :--- | :--- |
| `planned` | Written, reviewed, possibly approved for later; no phase started. |
| `active` | In execution; at most one active phase. |
| `blocked` | Waiting on a decision or external dependency; write the next action. |
| `done` | Every acceptance criterion passed; file lives in `done/`. |
| `dropped` | Abandoned; reason recorded; file lives in `done/`. |

Dates are ISO (`2026-12-14`). One status line per plan, near the top.

## Plan file format

Required sections, in order:

1. **Title** — the outcome, not the activity (`telegram-qr-login`, not `work-on-telegram`).
2. **Status** — status, opened date, closed date when done, phase or milestone.
3. **Goal** — two to four sentences a user would recognize.
4. **Decisions** — table of decision and choice; include the rejected alternative in Context or Design.
5. **Non-goals** — what this effort deliberately does not touch.
6. **Context** — current state with file paths; research facts with versions and dates.
7. **Design** — behavior, ids, schema, API surface. Concrete types and payloads.
8. **Phases** — checkboxes, one commit each, each with Files, Verify, Exit, and Notes after landing.
9. **Acceptance criteria** — testable, user-visible outcomes.
10. **Test matrix** — optional; required for behavior that spans accounts, networks, or migrations.
11. **Risks** — each with a mitigation or a monitoring plan.

Writing rules:

- Decisions are decisions. Options belong in the text only when the chosen one needs justification.
- No invented APIs. Cite the package version you checked.
- Use repo-relative file paths.
- No secrets, tokens, phone numbers, or personal paths.
- No AI attribution anywhere.

## Phase rules

- A phase is one clean commit and one session of work. If it cannot be verified in one sitting, split it.
- Verify is a command or a named manual check, never "looks good".
- Tick a box only after the verify step passes.
- Add a `Note:` after landing when a manual check remains or a surprise changed the design.
- Gates in `ROADMAP.md` are hard stops: report, wait for go-ahead, then continue.
- Do not bundle two phases in one commit to save time; it makes the gate review dishonest.

## Roadmap linkage

Every named effort appears once in `ROADMAP.md` Current status:

```md
- **<Topic>:** <state>; plan: [<slug>.md](./plans/ongoing/<slug>.md).
```

Packages use:

```md
- [ ] **<N.M> <Name>**
  - Files: `path`, `path`.
  - Done when: observable behavior.
  - Plan: [<slug>.md](./plans/ongoing/<slug>.md) (only when a plan exists).
```

When the plan closes, change the link to `./plans/done/<slug>.md` and restate the outcome in the roadmap line. Priority decisions live in the roadmap; design lives in the plan.

## Doc update map

| Change | Update |
| :--- | :--- |
| Product scope or Phase boundary | `BLUEPRINT.md` |
| Package status, gates, remaining gaps | `docs/ROADMAP.md` |
| Engine C ABI, queries, commands, events | `docs/ENGINE.md` |
| IPC contract, data paths, process layout | `docs/ARCHITECTURE.md` |
| Pinned versions or platform facts | `docs/RESEARCH.md` |
| Release steps or artifacts | `docs/RELEASING.md` |
| Agent rules or verification set | `AGENTS.md` |

## Closing checklist

- [ ] Status line `done`, dates filled, outcome sentence added.
- [ ] File moved to `docs/plans/done/`.
- [ ] Roadmap checkbox ticked and Current status updated.
- [ ] Plan links updated from `ongoing/` to `done/`.
- [ ] Acceptance criteria verified or listed as manual.
- [ ] Owning docs updated per the map.
- [ ] `git status` and `git diff` reviewed; secret grep clean.

## Template

```md
# <Outcome>

Status: planned · Opened 2026-12-14 · <phase or milestone>

## Goal

<Two to four sentences. User-visible outcome.>

## Decisions

| Decision | Choice |
| :--- | :--- |
| <Question> | <Chosen answer and why> |

## Non-goals

- <What this deliberately does not do.>

## Context

- Current state: `path`, `path`.
- Research: <fact> (<version>, checked <date>).

## Design

<Behavior, schema, ids, API surface. Include the rejected alternative.>

## Phases

- [ ] **P1 <Name>** — <what changes>.
  - Files: `path`, `path`.
  - Verify: `<command>`.
  - Exit: <observable check>.

## Acceptance criteria

- <Testable, user-visible outcome.>

## Test matrix

| Case | Expected |
| :--- | :--- |
| <Case> | <Expected> |

## Risks

1. **<Risk>.** <Mitigation.>
```

## Anti-patterns

- Plan as diary: append-only notes with no decisions or exit checks.
- Roadmap as design doc: long rationale in the status list.
- Ticking boxes without running Verify.
- Starting a Phase 2 plan without an explicit override.
- Closing a plan and leaving `ongoing/` links behind.
- Copying the same fact into three docs; link instead.
