---
name: prd-blueprint-standard
trigger: model_decision
description: "Stack-agnostic architectural standard for drafting, parallel wave partitioning, and TDD RGR enforcement."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# PRD Blueprint Standard & Multi-Agent Architectural Governance

This document serves as the authoritative, stack-agnostic, single source of truth (SSOT) for drafting, parallel wave partitioning, strict TDD Red-Green-Refactor (RGR) discipline, live progress tracking, and post-execution metadata reconciliation for technical planning documents (**Master PRD / Blueprint**) across all ACS monorepo suites and buyer repositories adopting ACS workflows.

Reference implementation case study (100/100 score):  
👉 [`.claude/plans/cli-modernization-and-build-tag-isolation/index.md`](../../.claude/plans/cli-modernization-and-build-tag-isolation/index.md)

---

## 1. Planning Thresholds: Three Execution Tiers

> **Disambiguation Note**: The **three execution tiers** defined here (`Tier 1 Direct Execution`, `Tier 3 Tasklist-Only`, `Tier 2 Mandatory PRD`) govern *how tasks are dispatched and executed*.

### 1.0 Trigger Basis: Evidence, Not Verbs

Tier assignment is decision-deterministic, machine-evaluable, and ordered strictly by evidence priority (`src/internal/hookengine/handlers_pretool.go:1127-1172`). Prose verb keywords NEVER decide an execution tier:

1. **Structured Fields Decide First**: Evaluates explicit structured fields in dispatch `tool_input`:
   - `task_kind == "operational"` admits **Tier 3 (Tasklist-Only)**.
   - `direct_execution: true` (or prompt token `[direct-execution]`) admits **Tier 1 (Direct Execution)**.
   - `blueprint_path` (approved, fresh) admits **Tier 2 (Mandatory PRD)**.
2. **Extracted Evidence Decides When Structured Claims Are Absent**: Zero code-file tokens default to **Tier 3 (Tasklist-Only)** UNLESS cross-domain bulk code scope is detected.
3. **Advisory-Only Verb Scan**: Action verbs are human-facing advisory signals only; they CANNOT force a PRD onto non-code operational work.

### Three-Tier Decision Matrix

| Task Conditions / User Request | Execution Policy | Mandatory Workflow |
|---|---|---|
| **Deterministic, 1 package boundary, 1-2 code files, <100 LOC diff, zero DB/DDL, zero exported contract break** | **Tier 1: Direct Execution** | Execute directly without PRD. Apply TDD, atomic commit, and report. Flag: `direct_execution: true`. |
| **Multi-step content/data production via proven pipeline (zero code-file targets or task_kind="operational")** | **Tier 3: Tasklist-Only** | Execute via active Kanban card (`status: in_progress`) + step-by-step checklist. Flag: `task_kind: "operational"`. |
| **Full-stack changes (UI + API), >=3 code files, multi-domain, database schema/DDL, daemon/lifecycle, or failure escalation (2-strike)** | **Tier 2: Mandatory PRD Planning** | **MUST** draft modular PRD in local repo: `.claude/plans/<suite-name>/` (`index.md` + `phase-*.md`). Hard Gates 1 ➔ 2 ➔ 3 mandatory. |

### Architectural Triggers & Circuit Breakers (MANDATORY PRD)
1. **Full-Stack Barrier**: Any task touching both Frontend UI and Backend API MUST use a Master PRD Blueprint.
2. **Daemon Risk Barrier**: Any task modifying service lifecycle, path resolution (`cliconfig`), or embedded static bundle pipelines MUST use a Master PRD Blueprint.
3. **Failure Escalation Circuit Breaker**: If a direct execution attempt or targeted fix fails 2 consecutive times, STOP and author a structured Master PRD immediately.

### ⛔ STRICT PROHIBITION: Built-in `EnterPlanMode`
- All technical architecture documents **MUST** be authored directly in the local repository: `.claude/plans/<suite-name>/index.md` alongside modular sub-phases (`phase-01-*.md`, etc.).

---

## 2. Directory Structure & Modular Hierarchy

Every plan MUST be decomposed into modular units:

```text
.claude/plans/<suite-name>/
├── index.md                                  ← Master PRD Blueprint (Control Map, Wave Matrix & DAG)
├── phase-01-<sub-topic-slug>.md              ← Self-contained Technical Spec Phase 1 (Air-gapped)
├── phase-02-<sub-topic-slug>.md              ← Self-contained Technical Spec Phase 2 (Air-gapped)
└── phase-NN-<sub-topic-slug>.md              ← Self-contained Technical Spec Phase N (Air-gapped)
```

---

## 3. Master PRD Standard Format (`index.md`)

> 📖 **Full Template & Schema**: See [references/prd-templates-ref.md](./references/prd-templates-ref.md#1-master-prd-standard-format-indexmd) for complete template schema and examples.

The `index.md` document serves as the **Orchestrator Control Map** and MUST contain 8 standardized sections:
1. **Structured Metadata Header**: Target repository, tech stack, semver versions, status, timestamps, verification verdict, and primary keywords.
2. **🎯 Executive Summary & Strategic Vision**: Incident context, pain points, architectural end state.
3. **🎨 Visual & Interface Design**: ASCII terminal evolution (CLI/backend) or responsive 8-state wireframes (web/GUI).
4. **🌊 Parallel Multi-Agent Execution Waves (DAG Matrix)**: Contract-first (vertical slice) or air-gapped waves (exclusive file locks).
5. **📋 Sub-Phase Breakdown Table**: Air-gapped boundaries, target files, parallel wave assignment, status.
6. **🎯 Measurable KPIs & Success Criteria (Section 6)**: Quantitative SLA, token density, error rate, accessibility targets.
   - **Section 6.1 Formal Traceability Matrix**: 1:1 requirement coverage, full-path binding, and deterministic assertions.
7. **🧪 Concrete End-to-End Test Scenarios (Section 7)**: Given-When-Then scenarios covering happy path and error recovery.
8. **📦 Artifact Contract & Verification Matrix (Section 8)**: Deterministic mapping of wave inputs, actions, and verifiable evidence.

---

## 4. Sub-Phase Standard Format (`phase-XX-*.md`)

> 📖 **Full Template & Schema**: See [references/prd-templates-ref.md](./references/prd-templates-ref.md#2-sub-phase-standard-format-phase-xx-md) for sub-phase execution specification.

Each sub-phase document is a self-contained execution specification:
1. **Header Metadata**: Parent Plan, Target Modul / File, Parallel Wave, Author, Status, Created/Completed timestamps.
2. **🎯 1. Objective & Scope**: Structured In-Scope and Out-of-Scope boundaries.
3. **🏛️ 2. Architectural Design & Implementation Detail**: Algorithms, data structures, state machines.
4. **🎨 3. Visual & Wireframe Rule**: Terminal ASCII stream (CLI) or 8-state wireframe (GUI).
5. **📋 4. Technical Contracts & Data Schemas**: Type definitions, DDL migrations, REST contracts.
6. **🧪 5. Test Strategy & Assertion Matrix (TDD RGR)**: Strict Red-Green-Refactor cycle.
7. **📦 5b. Micro-Chunk Dispatch Units**: Single-responsibility units (1-2 files max, single domain, <= 2 minutes execution).
   - Single-chunk dispatch invariant: Lead Orchestrator MUST dispatch exactly ONE chunk per turn.
8. **✅ 6. Definition of Done (DoD) Checklist**: Verified checkboxes (`- [x]`).

<!-- gate-contract:begin -->
### 4-Anchor Dispatch Mandate & Hook Gate Interception
Every dispatch MUST contain all 4 mandatory context anchors:
1. **Workspace Path**: Explicit working directory or target suite path (e.g., {{PROJECT_ROOT}} or .claude/plans/<suite>/).
2. **Ground-Truth Logs / Baseline Evidence**: Concrete audit report ID, AST citation, test error snippet, or file:line reference.
3. **Target File Boundaries**: Explicit air-gapped list of target files (e.g., Target Modul / File: path/to/file.ext).
4. **Template Contracts**: Reference to the SSOT template contract (e.g., .agents/templates/prd/index.template.md or phase.template.md).

REJECTION INVARIANT (Fail-Closed Protocol): If ANY of the 4 mandatory anchors are missing, vague, or empty, you are STRICTLY FORBIDDEN from guessing, exploring open-endedly, or performing unanchored actions. You MUST IMMEDIATELY HALT and respond with an explicit rejection notice specifying which anchors are missing.

<!-- gate-contract:end -->

---

## 5. Sequential Validation Gates (Hard Gates 1 ➔ 2 ➔ 3)

1. **Hard Gate 1 (Baseline Re-Audit & Confidence Score ≥97%)**:
   - Independent sub-agent (`architect`/`critic`) verifies blueprint against current disk AST ground truth.
   - Confidence score MUST reach ≥97% before submission.
2. **Hard Gate 1B (Post-Review Re-Audit Loop)**:
   - When blueprint is updated after feedback, re-audit against live AST ground truth before seeking execution approval.
3. **Hard Gate 2 (STOP & Approval Gate)**:
   - Orchestrator MUST STOP and request formal review and approval from Division PM (routine) or CEO Anke (cross-cutting).
   - Zero code mutation or file editing permitted before explicit approval.
4. **Hard Gate 3 (Per-Wave Independent Verifier Gatekeeper)**:
   - Execution supervisor (verifier role, `model: opus`) conducts cold audit on every completed wave.
   - Evaluates: clean typecheck, 0 lint errors, 100% test pass, DoD complete, atomic commits.
   - Format: `VERDICT: PASS(100%) | REJECT`. Rejections include `file:line` evidence and remediation checklist. Next wave remains locked until PASS.

---

## 6. Live Progress Tracking & Git Governance

1. **Kanban Synchronization**: Resolve existing card via `blueprint_path` lookup and update status (`in_progress` -> `done`). Do NOT call `kanban_create` for PRDs (managed by `blueprint-sync`).
2. **Clean Working Tree Invariant (R7b)**: Whenever PRD files are created or updated in `.claude/plans/<suite>/`, immediately commit them with `docs(plans): ...`.
3. **Multi-Session Isolation**: Zero cross-session mutation, granular git staging (`git add <file>`), no blind directory purging.
<!-- ACS workflow v1.48.0+4d97b00 -->
