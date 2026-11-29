---
name: mcp-governance
trigger: model_decision
description: "MCP tool selection matrix, 4-tier browser synergy, anti-bot tiers, and lazy-loading best practices."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# MCP Tool Selection Matrix & Browser Automation Governance

Authoritative standard for selecting tools across built-in capabilities, ACS MCP servers, and browser automation engines to maximize token efficiency, accuracy, and anti-bot reliability.

> 📖 **Tool Catalog & Ephemeral SOP**: Full 82-tool catalog and browser toggle instructions are in [references/mcp-tool-matrix-ref.md](./references/mcp-tool-matrix-ref.md).

---

## 0. Authoritative 4-Tier Execution Hierarchy (Speed & Latency Invariant)

All agents and models across the ACS ecosystem MUST strictly adhere to the 4-tier execution speed hierarchy:

1. **Tier 1 (Primary / Zero-Shell)**: Native MCP Tools `acs:core` (Claude Code & Antigravity IDE)
   - **Tools**: `kanban_*`, `search_memory`, `read_memory`, `save_memory`, `search_code`, `searchGitHub`, `web_search_exa`, `deep_research_exa`, `query-docs`, `lsp_*`.
   - **Latency**: <2ms (in-process persistent stdio RPC).
   - **Anti-Raw-Shell Query Rule**: Sub-agents MUST NOT use raw shell tools (`find`, `grep`, `cat`, `curl` via Bash) to query code or project context. Always use Tier 1 Native MCP Tools.
2. **Tier 2 (CLI Fastpath)**: Binary Subcommands `acs ...` (5-15ms latency, SQLite WAL).
3. **Tier 3 (Direct Store)**: Direct SQLite WAL queries (`acs-memory.db`).
4. **Tier 4 (Last-Resort Fallback ONLY)**: Stateless HTTP REST via `curl` (:20130).
   - **STRICT PROHIBITION**: Forbidden whenever Tier 1 and Tier 2 are operational! Reserved exclusively as emergency circuit breaker when stdio transport crashes.

---

## 1. Information Retrieval & Research Matrix

| Requirement | Primary Tool | Fallback / Alternative | Scope & Rationale |
|---|---|---|---|
| **Fast & General Web Queries** | `acs:core` (`web_search_exa`, `answer_exa`) | Tier 4 REST `:20130` (stdio down only) | Low token cost, quick factual lookups. |
| **Architectural Research** | `acs:core` (`deep_research_exa`, `read_research_article`) | Tier 4 REST `:20130` (stdio down only) | Semantic search via Exa, deduplication, structured digests. |
| **Library Documentation** | `acs:core` (`resolve-library-id` ➔ `query-docs`) | Tier 4 REST `:20130` (stdio down only) | Official docs (React, Fiber, Tailwind). Zero hallucinations. |
| **Real-World Code Patterns** | `acs:core` (`searchGitHub` via grep.app) | Tier 4 REST `:20130` (stdio down only) | Public GitHub repository patterns and syntax. |
| **Local Repo Code Search** | `acs:core` (`search_code`, SQLite FTS trigram) | `Grep` (content) / `Glob` (file path) | Sub-10ms query. Zero-config polyglot auto-warmup. Scoped by `project` and `workspace_path`. Always use `Glob` for file paths, never `Grep`. |

---

## 2. Browser Automation Synergy & Anti-Bot Tiers

```text
[Visual Screen / DevTools]      -> Tier 0: Built-in Chrome DevTools
[Headless Background]           -> Tier 1: ACS Browser (seleniumbase_mcp Pure CDP, headless=True)
[Human-in-the-Loop Login / 2FA] -> Tier 2: ACS Browser Headed + Profile (start_browser(headless=False, profile="<name>"))
[Hardened Anti-Bot / UC Mode]   -> Tier 3: SeleniumBase Pure CDP / UC Mode
```

### Human-in-the-Loop Login & Persistent Session Reflex (`acs-browser`)
- `start_browser(url="about:blank", headless=None, ad_block=False, proxy=None, profile=None, user_data_dir=None)`:
  - Use `headless=False` + `profile="<name>"` (e.g. `"work"`) when auth, 2FA, or manual anti-bot verification is needed. Opens a visible Pure CDP window and persists cookies/session under `~/.acs/data/acs-browser-data/<profile>`.
  - Pause for user manual login, then continue automating the authenticated session via MCP.
  - Use `headless=True` for unattended background verification and scraping.

### Ephemeral Browser Lifecycle Architecture
1. **Token Conservation**: `acs-browser` MCP introduces ~8,000 tokens of schema overhead.
2. **Non-Web Projects**: Disabled by default in `mcpServersDisabled` in `.mcp.json`.
3. **On-Demand Activation**:
   - Before web verification: `acs mcp enable acs-browser`
   - After testing completes: `acs mcp disable acs-browser`
   - Context window is restored to lean footprint immediately.

---

## 3. Context Window Protection & Token Budget

1. **Default to Lazy Loading**: Non-critical MCP tools MUST be loaded lazily (full schemas retrieved only upon explicit invocation).
2. **Targeted Scoping**: Do not dump entire page DOM strings into prompt context. Use focused CSS selectors and `wait_for_element`.
3. **Session & Tab Cleanup**: Always close browser sessions (`close_browser`) upon task completion to prevent resource leaks.
<!-- ACS workflow v1.48.0+6764ada -->
