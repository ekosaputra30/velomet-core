---
name: browser-automation
trigger: model_decision
description: "Browser automation governance for acs-browser (seleniumbase_mcp Pure CDP): anti-conflict synergy with Desktop Chrome DevTools, headed+profile human-in-the-loop login reflex, and ephemeral MCP lifecycle."
---

<!-- ⚠️ INTERNAL RUNTIME MIRROR — UPSTREAM SSOT: agentic-stack/shared/rules/ -->

# Browser Automation Governance (`acs-browser` Pure CDP)

Authoritative standard for `acs-browser` (`seleniumbase_mcp` Pure CDP, 21 tools) across ACS agents and skills.

---

## 1. Anti-Conflict Synergy (Desktop Chrome DevTools vs `acs-browser`)

| Layer | Engine | Use Case | Conflict Rule |
|---|---|---|---|
| **Tier 0: Visual Screen** | Built-in Desktop Chrome DevTools | Localhost inspection when user's active desktop Chrome is already open | Do NOT attach `acs-browser` to the user's live Chrome user-data-dir. |
| **Tier 1: `acs-browser` Headless** | `seleniumbase_mcp` Pure CDP (`headless=True`) | Background automation, UI verification, screenshots, DOM checks, anti-bot | Default for unattended tasks; isolated under `~/.acs/data/acs-browser-data/`. |
| **Tier 2: `acs-browser` Headed + Profile** | `seleniumbase_mcp` Pure CDP (`headless=False, profile="<name>"`) | Human-in-the-Loop login, 2FA, OAuth, CAPTCHA, persistent authenticated sessions | Opens visible Pure CDP window; pause for user login, then resume via MCP. |

---

## 2. Canonical `start_browser` Signature & Human-in-the-Loop Login Reflex

```python
start_browser(
    url="about:blank",
    headless=None,
    ad_block=False,
    proxy=None,
    profile=None,
    user_data_dir=None,
)
```

- **Human-in-the-Loop Login / 2FA**: Pass `headless=False` and `profile="<name>"` (e.g. `profile="work"`).
  1. `headless: false` opens a **headed** Pure CDP browser window visible on screen so the user can complete manual login, 2FA, or anti-bot challenges while the agent remains attached via MCP.
  2. `profile: "<name>"` (or explicit `user_data_dir`) persists cookies and session state under `~/.acs/data/acs-browser-data/<profile>`.
  3. Pause and prompt the user to finish authentication in the visible window, then continue automation via MCP on the same session.
- **Background Automation**: Pass `headless=True` (with optional `profile` to reuse an already-authenticated session).

---

## 3. Canonical 21-Tool Catalog (`19 + 2`)

| Category | Tools |
|---|---|
| **Lifecycle & Navigation** | `start_browser`, `open_url`, `switch_to_frame`, `switch_to_default_content`, `close_browser` |
| **Interaction & Input** | `click`, `type_text`, `press_key`, `hover`, `select_option`, `scroll_to` |
| **Inspection & State** | `get_text`, `get_page_source`, `get_current_url`, `get_title`, `execute_script`, `wait_for_element`, `take_screenshot`, `get_cookies` |
| **OCR & PDF Extraction** | `browser_ocr`, `browser_pdf_extract_text` |

---

## 4. Ephemeral MCP Lifecycle SOP

`acs-browser` adds ~8,000 tokens of schema overhead when active. Keep it disabled by default in non-web projects:
1. Enable before browser work: `acs mcp enable acs-browser`
2. Run automation (or delegate to `fons` / `acs-browser-agent`).
3. Clean up session with `close_browser`, then disable: `acs mcp disable acs-browser`.
<!-- ACS workflow v1.48.0+46b78f9 -->
