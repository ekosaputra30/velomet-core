---
name: kanban-governance
trigger: model_decision
description: "Antigravity Kanban and Universal Agentic task lifecycle synchronization rules and project scoping."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# Antigravity Kanban & Universal Agentic Task Lifecycle Governance

Every agent (Claude Code, Antigravity IDE, Hermes, Lead Orchestrator) MUST proactively adhere to the Kanban board lifecycle across the four hierarchical card tabs:
1. **Files & Blueprints (`files`, `blueprint_path`)**: Registered file paths and linked PRD blueprints.
2. **Plan Checklist & Pre-Audit (`plan_content`, `pre_verification_content`)**: Structured Markdown checklist (`- [ ]`, `- [x]`) and pre-execution architectural audit evidence.
3. **Metadata & Commits (`commit_ids`, `assignee`, `worker`)**: Linked git commit SHAs, acting agent identity, and execution state.
4. **Walkthrough & Verification (`walkthrough_content`)**: Comprehensive test logs, empirical verification, and DoD evidence.

> 📖 **Full Schemas & API Payloads**: See [references/kanban-schemas-ref.md](./references/kanban-schemas-ref.md) for full JSON models and endpoints.

---

## 1. Priority Classification & SLA Governance (P0 - P3)

| Tier | Code & Level | Indicator | Semantic Scope & Trigger Conditions | Scheduling & Execution SLA |
|---|---|---|---|---|
| **P0** | `P0 - Urgent (Critical)` | 🔴 | Production outages, severe regressions, critical security vulnerabilities, corrupted state, release blocks. | Immediate execution. Preempts non-P0 tasks. Continuous triage. |
| **P1** | `P1 - High` | 🟠 | Core milestone deliverables, primary feature requirements, major architectural refactoring. | Top backlog priority. Scheduled in active wave. |
| **P2** | `P2 - Medium` | 🔵 | Standard engineering enhancements, routine refactoring, non-breaking tech debt. | Default priority for standard tasks. |
| **P3** | `P3 - Low` | ⚪ | Minor polish, non-blocking cosmetic updates, documentation nits. | Opportunistic execution. Deferrable. |

---

## 2. Five-Column Lifecycle Governance

```text
[ Backlog ] ──> [ Ready ] ──> [ In Progress ] ──> [ Review ] ──> [ Done ]
```

1. **Backlog (`backlog`)**: Unclaimed tasks awaiting initial grooming or blueprint association.
2. **Ready (`ready`)**: Fully groomed and approved tasks with blueprint path (`blueprint_path`), claimed files (`files`), and pre-audit checklist (`plan_content`).
3. **In Progress (`in_progress`)**:
   - Actively claimed task under implementation.
   - **MANDATORY TRANSITION**: Immediately update card status to `in_progress` when execution begins. Leaving active work in `ready` or `backlog` while coding is strictly forbidden.
   - Enforce TDD Red-Green-Refactor cycle. Checkboxes in Tab 2 actively marked `- [x]`.
4. **Review (`review`)**: Work completed; independent Verifier (`model: opus`) conducts audit. Regressions route back to `in_progress`.
5. **Done (`done`)**: 100% checklist items completed (`- [x]`), valid commit SHAs linked (`commit_ids`), and walkthrough evidence attached (`walkthrough_content`).

---

## 3. Dual Verification Reports Protocol

1. **Pre-Audit Report (Tab 2: `pre_verification_content`)**:
   - Conducted before implementation starts. Baseline verification against live AST ground truth, confidence score >=97%, and risk analysis.
2. **Post-Execution Walkthrough Report (Tab 4: `walkthrough_content`)**:
   - Authored upon implementation completion. Live test runner output (100% pass), typechecker/linter results, zero regressions confirmation.
3. **Commit Token Format (`commit_ids`)**: Accepts `<sha>|<phase>` (e.g. `296624bab|phase-04`).

---

## 4. Direct Execution Card Standard (Single-Turn & Direct Fix Tasks)

Every direct execution task card MUST include:
1. **Title**: Structured conventional commit format (`fix(subsystem): concise description`, max 70 chars).
2. **Description**: Problem statement, affected components, implemented solution.
3. **Plan Checklist (`plan_content`)**: At least 2 atomic items (reproduce/isolate, implement fix, verify with tests).
4. **Claimed Files (`files`)**: Array of modified file paths.
5. **Linked Commits (`commit_ids`)**: Git commit SHAs.
6. **Walkthrough Evidence (`walkthrough_content`)**: Test runner output and verification summary.

---

## 5. Universal Tooling: Native MCP First Invariant

All agents MUST strictly adhere to the 4-tier execution speed hierarchy:
1. **Tier 1 (Primary / Zero-Shell)**: Native MCP Tools `acs:core` (`kanban_update`, `kanban_artifacts`, `kanban_summary`, `kanban_card_by_ref`, `kanban_create`, `kanban_claim_files`, `kanban_list`) via persistent stdio RPC (<2ms latency).
2. **Tier 2 (CLI Fastpath)**: Subcommands `acs kanban ...` (5-15ms latency).
3. **Tier 3 (Direct Store)**: Direct SQLite WAL queries (`acs-memory.db`).
4. **Tier 4 (Last-Resort Fallback ONLY)**: Stateless HTTP REST via `curl` (:20130). Strictly forbidden when Tier 1 or Tier 2 is operational.

### Step 0: Pre-Creation Search Probe & Anti-Duplication
Before invoking `kanban_create`:
1. Query `kanban_list(project="<project>")` or `kanban_card_by_ref`.
2. Check for active cards with matching `blueprint_path` or title.
3. Claim existing cards via `kanban_update` instead of creating duplicates.
4. **PRD Blueprint Auto-Sync Invariant**: `kanban_create` is strictly forbidden for PRD blueprints (`.claude/plans/<slug>/index.md`), which are auto-synced by the `blueprint-sync` daemon.
<!-- ACS workflow v1.48.0+0f9c912 -->
