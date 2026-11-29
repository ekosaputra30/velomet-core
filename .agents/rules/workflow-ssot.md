---
name: workflow-ssot
trigger: model_decision
description: "Authoritative Single Source of Truth for Unified Workflow Contract (v2), execution tiers, and dual-adapter runtime."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# Unified Workflow Contract & Multi-Agent Execution SSOT (`hook-gate-contract/v2`)

This document serves as the authoritative, stack-agnostic, single source of truth (SSOT) for the **Unified Workflow Contract** (`hook-gate-contract/v2`). It defines the universal contract governing task evaluation, agent dispatch, multi-phase architectural planning, quality gate verdicts, Kanban synchronization, and runtime policy enforcement across all supported agent runtimes (Claude Code, Hermes Agent, Antigravity).

---

## 1. Contract Identification & Schema SSOT

The unified workflow contract is machine-evaluated, version-controlled, and embedded directly into the native ACS Go binary:
- **Contract Version Identifier**: `hook-gate-contract/v2`
- **Canonical Schema Definition**: `src/internal/hookengine/gatecontract/contract.json`
- **Full JSON Schema & Contracts Reference**: [references/workflow-contracts-ref.md](./references/workflow-contracts-ref.md)

---

## 2. Three-Tier Execution Architecture (Direct / Tasklist-Only / Mandatory PRD)

Task execution tier assignment is deterministic, machine-evaluable, and evaluated strictly by structured payload and extracted evidence. **Prose verbs NEVER decide an execution tier.**

### 2.1 Evidence-First Trigger Hierarchy

1. **Structured Fields Decide First**: Evaluated before running heuristic analysis:
   - `task_kind == "operational"` admits **Tier 3 (Tasklist-Only)**.
   - `direct_execution: true` (or `[direct-execution]`) admits **Tier 1 (Direct Execution)**, subject to strict boundary validation.
   - `blueprint_path` (approved, fresh, certified >=97%) admits **Tier 2 (Mandatory PRD)**.
2. **Extracted Evidence Decides When Structured Claims Are Absent**: Zero code-file tokens default to **Tier 3 (Tasklist-Only)** UNLESS cross-domain bulk code scope is detected.
3. **Advisory-Only Action Verbs**: Human-facing prose verbs ('create', 'add', 'fix', 'upgrade', 'design', 'refactor', 'build') are advisory signals only.

### 2.2 Tier Specifications

| Attribute | Tier 1: Direct Execution | Tier 3: Tasklist-Only | Tier 2: Mandatory PRD |
|---|---|---|---|
| **Contract ID** | `direct` | `tasklist` | `prd` |
| **Target Scope** | 1-2 code files (1 core + 1 unit test, or 2 tightly-coupled files in same package) | Multi-step operational, content, translation, or data-artifact work via proven pipeline | Full-stack, cross-module, database/DDL, daemon lifecycle, or large code changes |
| **Max Files** | `max_files: 1` (tolerance: 2 files within 1 package boundary) | `max_files: 7` | `max_files: -1` (unbounded) |
| **Requires PRD** | `false` | `false` | `true` |
| **Domain Boundary** | Exactly 1 homogeneous domain | Non-code content/pipeline output | Multi-domain permitted (partitioned into air-gapped waves) |
| **LOC Ceiling** | < 100 LOC total diff | Arbitrary operational data | Unbounded (chunked <=100 LOC diff per turn) |
| **DDL / Daemon** | STRICTLY FORBIDDEN (zero schema/daemon mutation) | STRICTLY FORBIDDEN (zero schema/daemon mutation) | Permitted (under Wave 1 Contract Freeze) |
| **Dispatch Flag** | `"direct_execution": true` (or `[direct-execution]`) | `"task_kind": "operational"` | `blueprint_path: ".claude/plans/<suite>/index.md"` |
| **Workflow** | Worker TDD RGR ➔ atomic commit ➔ verifier audit | Active Kanban card (`in_progress`) ➔ step checklist ➔ per-step proof | Master PRD (`index.md`) + modular phases (`phase-XX`) ➔ Gates 1➔2➔3 |

---

## 3. The 4-Anchor Dispatch Mandate & Refusal Protocol (`prd-workflow-gate`)

Every agent dispatch across all execution tiers MUST carry all 4 mandatory context anchors:

1. **Workspace Path (`workspace_path`)**: Explicit absolute working directory or target suite path.
2. **Ground-Truth Logs / Baseline Evidence (`ground_truth`)**: Concrete audit report ID, AST citation, test error snippet, or file:line reference.
3. **Target File Boundaries (`file_boundaries`)**: Explicit air-gapped list of target files designated with `[NEW]` or `[AMEND]`.
4. **Template Contracts (`template_contracts`)**: Citation of authoritative template contract (`.agents/templates/prd/index.template.md`, etc.).

**Fail-Closed Refusal Protocol**: Missing anchors or schema mutations halt execution with Exit Code 2 (`ANCHOR-REFUSAL: missing anchor <id>` or `SCHEMA-REFUSAL: <rule_id>`). Guessing or unanchored execution is strictly forbidden.

---

## 4. Universal Quality Gate & Verdict Standard

Multi-agent execution enforces a 4-gate validation lifecycle:

```text
[User Intent] ➔ [Auditor Baseline] ➔ [PRD Draft] ➔ [Hard Gate 1: Re-Audit (>=97%)] ➔ [Hard Gate 2: Approval] ➔ [Wave Execution] ➔ [Hard Gate 3: Verifier (Pass 100%)] ➔ [Final Gate: Live E2E]
```

1. **Hard Gate 1 (Baseline Re-Audit & Confidence ≥97%)**: Independent sub-agent (`architect`/`critic`) audits blueprint against current disk AST ground truth.
2. **Hard Gate 1B (Post-Review Re-Audit Loop)**: Any revision following review MUST trigger an independent re-audit loop.
3. **Hard Gate 2 (Stop & Request Approval)**: Orchestrator MUST STOP and present architecture summary to Division PM (routine) or CEO Anke (cross-cutting). Zero code mutation permitted prior to formal approval.
4. **Hard Gate 3 (Per-Wave Validation Gatekeeper)**: Cold audit on completed waves by independent Verifier (`model: opus`, `verifier` role). Evaluates typecheck, linters, 100% test pass, DoD compliance, atomic commits, clean working tree.
   - **Append-Only Convergence Delta**: Rejections append `## Wave N Convergence Delta` to the phase file with `[ ] CONV-NN` checklist. The wave stays LOCKED until every item is verified `[x] CONV-NN`.
5. **Universal Verdict Format**:
   - `VERDICT: PASS(100%) | REJECT` (minimum confidence threshold 97%).

---

## 5. P9 Micro-Chunk Ceilings & Execution Invariants

| Metric | Ceiling | Enforcement |
|---|---|---|
| **Max Chunks per Phase** | 4 chunks | Hard ceiling in sub-phase design |
| **Files per Chunk** | 1-2 files | 1 core source file + 1 unit test, or 2 tightly-coupled files in same package |
| **Domain Scope** | Exactly 1 domain | Strict domain homogeneity; zero cross-stack mixing |
| **Steps per Chunk** | <= 3 steps | Focused execution scope |
| **Tool Calls per Chunk** | <= 5 calls | Low reasoning overhead |
| **Turn Duration Target** | 30-60 seconds | Maximum ceiling: <= 2 minutes |
| **Diff Size Ceiling** | < 100 LOC diff | Granular, reviewable changes |
| **Watchdog Heartbeat** | <= 5 minutes | Zero dormant waiting; 3-checkpoint SLA (5m, 10m, 15m) |
| **Task SLA Ceiling** | 15 minutes | Hard timeout triggering intervention |

### Core Invariants:
1. **Domain Homogeneity**: Never mix Go backend, TypeScript UI, and Markdown docs in one chunk.
2. **Single-Chunk Dispatch**: Lead Orchestrator MUST dispatch exactly ONE chunk per turn.
3. **Per-Chunk Atomic Commit (R7)**: Every micro-chunk MUST be committed locally immediately upon passing verification (`feat(...): ... [phase-XX]`).
4. **Autonomous Completion Reporting (R11)**: Emits `[IDLE BEACON]` over Session Bus at wave completion for autonomous CEO dispatch.

---

## 6. Dual-Adapter Runtime Enforcement & Adoption Parity

- **Dual-Adapter Parity**: Enforced identically across Claude Code (`manifest.json` hooks), Hermes Agent (`acs-gates` plugin), and Antigravity IDE (`.agents/hooks.json` via native binary `acs __hook exec <gate>`).
- **Autonomous Adoption**: `acs adopt [path] --auto` provides 1:1 deterministic parity with Workflow Studio UI, installing rules, personas, CLAUDE.md, git hooks, and project `.mcp.json`.
- **Token Budget Discipline**: Rules deploy with `trigger: model_decision`, file size capped at 24KB, targeting `< 5,000 tokens` active turn 0 footprint.
<!-- ACS workflow v1.48.0+e5c7472 -->
