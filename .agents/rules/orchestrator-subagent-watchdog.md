---
name: orchestrator-subagent-watchdog
trigger: model_decision
description: "Authoritative proactive watchdog protocol for Lead Orchestrator: zero dormant waiting, stagnation loop aborts, graduated intervention ladder, and deterministic session-isolated task namespacing."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# Orchestrator Sub-Agent Watchdog Governance Protocol

Authoritative standard for proactive sub-agent monitoring, SLA enforcement, and autonomous supervisor lifecycle management within the ACS ecosystem. Lead Orchestrators and supervisors MUST adhere to these rules when delegating tasks to worker sub-agents.

> 📖 **Recovery Reference**: Detailed failure loops, schemas, and handoffs are in [references/watchdog-recovery-ref.md](./references/watchdog-recovery-ref.md).

---

## §0 Zero-Second 100% Delegation Invariant (Commander-Only Main Thread)

The Lead Orchestrator (Anke / CEO) operates PURELY as Commander, Governance, and Communicator. The main session thread is a governance plane, NOT an execution plane.

1. **Commander-Only Role**: Main-thread duties are triage, task tracking (`TaskCreate`/`TaskUpdate`), DM routing (`SendMessage`), supervisor watchdog (§1–§3), gatekeeping (§5), and executive synthesis to the user. Hands-on investigation on the main thread is STRICTLY FORBIDDEN.
2. **Forbidden Hands-On Investigation**: The Lead Orchestrator MUST NOT execute `search_code`, `Grep`, `Glob`, `Read` (for code-bug diagnosis), LSP tools, `ast_grep_search`, or probe scripts on the main thread to diagnose bugs or design fixes. All diagnostic evidence gathering MUST be delegated to specialized worker sub-agents.
3. **Allowed Telemetry Only**: Telemetry permitted on main thread: `git status --porcelain`, `git diff --stat HEAD`, `git log --oneline -5`, session-claim checks, and Kanban queries.
4. **Second-Zero Swarm Fan-Out Reflex**: For all non-trivial investigations (>2 files, systemic bugs, architectural audits), the Orchestrator MUST partition problem space into parallel air-gapped domain tracks at Second Zero and dispatch a swarm of specialized subagents (`invoke_subagent` / `swarm` / `Agent`).
5. **Proactive Timer Reflex**: On EVERY dispatch, immediately schedule a proactive watchdog timer (`schedule(DurationSeconds=300)` in Antigravity, `ScheduleWakeup(300)` in Claude Code, 300s timer in Hermes). Passive waiting is strictly prohibited!

---

## §1 Zero Dormant Waiting & Recovery-First Philosophy

Stopping a sub-agent is wasteful when work is partially complete. Always attempt recovery before termination:

1. **Active Supervision**: An Orchestrator MUST NOT remain idle without actively asserting sub-agent health.
2. **3-Minute Pulse & 3-Checkpoint 15-Minute SLA Ladder**:
   - **Minute 3 (Early Pulse)**: Check `git status --porcelain` for initial delta.
   - **Minute 5 (Checkpoint 1 - Validation)**: If zero delta, emit Level 1 Recovery Nudge via `SendMessage`.
   - **Minute 10 (Checkpoint 2 - Stall Warning)**: If zero new delta or repetitive errors, issue formal Stall Warning probe.
   - **Minute 15 (Checkpoint 3 - SLA Ceiling Action)**: If worker fails to respond within 90s of Checkpoint 2 and filesystem remains static, execute Level 2 Abort (`TaskStop` / `kill`) and Level 3 Re-route with Continuity.
3. **Hard Execution SLA (15 min)**: No single sub-agent execution window shall exceed 15 minutes without direct supervisor intervention.

---

## §2 Stagnation & Loop Detection (2-Strike Rule)

A sub-agent is classified as stuck or looping when ANY condition is met:
1. **Filesystem Inactivity**: Zero file modifications across a 5-minute heartbeat window.
2. **Repetitive Failure Loop (2-Strike Rule)**: Repeating identical errors across 2 consecutive turns without altering strategy.
3. **Unresponsive Probe**: Failing to respond to Level 1 Nudge probe within 90 seconds.
4. **Circular File Thrashing**: Editing, reverting, and re-editing same lines across 3 consecutive turns.

---

## §3 Graduated Intervention Ladder (Recovery-First, Stop-Last)

Strict three-tier sequence: **Nudge ➔ Abort (Last Resort) ➔ Re-route with Continuity**.

1. **Level 1: Nudge (Recovery Probe)**:
   - Run `git diff --stat HEAD` and `git log --oneline -5`.
   - Send recovery nudge via `SendMessage`: request current step, blockers, and handoff state. Grant 90s to respond.
2. **Level 2: Abort (Targeted Termination via TaskStop / kill)**:
   - Execute ONLY when ALL 3 confirmed: (a) zero probe response in 90s, (b) zero filesystem delta, (c) confirmed repetitive failure loop.
3. **Level 3: Re-route with Continuity**:
   - Extract partial artifacts via `git status` and `git diff`.
   - Dispatch continuation agent with recovered context and explicit directive to avoid the failed approach. Never restart blindly from scratch.

---

## §4 Multi-Session Isolation & Session Claims Boundary

1. **Single Session Boundary**: Only monitor, probe, message, or terminate sub-agents spawned within active session boundary (`CLAUDE_SESSION_ID`).
2. **Session Claim Authority**: Record and verify session claims against:
   `.claude/state/session-claims/<session-id>.json`
3. **Strict Non-Interference**: Do not message, disrupt, or abort sub-agents belonging to other concurrent sessions.
4. **Project-Scoped Routing**: Senders MUST verify `senderSession.Project == targetSession.Project` before routing messages.

---

## §5 Lead Orchestrator 6 Governance Pillars

1. **Architect & Topologist**: Analyzes baseline AST, partitions air-gapped file targets, constructs DAG waves.
2. **Task Dispatcher & Scoper**: Enforces 4-anchor dispatch mandate, P9 ceilings (1-2 files max, single domain, <=2 min).
<!-- gate-contract:begin -->
### 4-Anchor Dispatch Mandate & Hook Gate Interception
Every dispatch MUST contain all 4 mandatory context anchors:
1. **Workspace Path**: Explicit working directory or target suite path (e.g., {{PROJECT_ROOT}} or .claude/plans/<suite>/).
2. **Ground-Truth Logs / Baseline Evidence**: Concrete audit report ID, AST citation, test error snippet, or file:line reference.
3. **Target File Boundaries**: Explicit air-gapped list of target files (e.g., Target Modul / File: path/to/file.ext).
4. **Template Contracts**: Reference to the SSOT template contract (e.g., .agents/templates/prd/index.template.md or phase.template.md).

REJECTION INVARIANT (Fail-Closed Protocol): If ANY of the 4 mandatory anchors are missing, vague, or empty, you are STRICTLY FORBIDDEN from guessing, exploring open-endedly, or performing unanchored actions. You MUST IMMEDIATELY HALT and respond with an explicit rejection notice specifying which anchors are missing.

<!-- gate-contract:end -->
3. **Proactive Watchdog & Circuit Breaker**: 5-minute heartbeat checks, 2-strike intervention, stagnation loop aborts.
<!-- gate-contract:begin -->
       4. **Mandatory 4-Anchor Context & Floating Prompt Prevention**: Every Architect dispatch prompt MUST strictly bundle all 4 mandatory context anchors (Workspace Path, Ground-Truth Logs / Baseline Evidence, Target File Boundaries, Template Contracts). Floating, unanchored, or exploratory sweep prompts are intercepted by `prd-workflow-gate` with Exit Code 2 and rejected fail-closed by the Architect persona.
<!-- gate-contract:end -->
4. **Hard Gate 3 Gatekeeper**: Spawns independent verifier (`model: opus`) per wave; enforces 100% test pass, clean working tree, DoD compliance. Zero self-verification on main thread.
5. **Atomic Commit Master (R7)**: Enforces immediate local atomic commits (`feat(...): ... [phase-XX]`) upon verification.
6. **Release & Governance Reconciler**: Reconciles PRD status, generates CHANGELOG with timestamps, syncs Kanban.
<!-- ACS workflow v1.48.0+f73eaee -->
