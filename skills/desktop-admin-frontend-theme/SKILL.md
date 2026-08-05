---
name: desktop-admin-frontend-theme
description: Design, implement, refactor, or audit a coherent theme system and UI language for desktop-oriented admin frontends. Use when Codex needs to build or refine a React/Tailwind/Vite management console, sidebar shell, data table, settings page, dashboard, modal, form, or multi-theme light/dark interface while preserving a tokenized visual system and desktop usability.
---

# Desktop Admin Frontend Theme

## Overview

Create a calm, compact, data-first desktop admin interface with a reusable semantic token system. Prefer CSS custom properties consumed by existing components and utility classes; adapt to the project's framework, build system, and current UI primitives instead of introducing a new component library by default.

## Operating principles

- Inspect the existing frontend before changing it. Locate the package manifest, app entry, global stylesheet, theme provider or persistence logic, shared components, routing shell, and build commands.
- Preserve the project's current framework and conventions. Do not add Ant Design, MUI, Chakra, shadcn, or another UI library unless the user explicitly requests it or the project already uses it.
- Keep visual decisions semantic and tokenized. Components should consume `--color-*`, `--space-*`, `--radius-*`, and `--shadow-*` tokens rather than scattering raw colors across JSX.
- Treat the desktop shell as a product surface: account for a persistent sidebar, window-sized layouts, keyboard use, dense tables, resizable content, long labels, and modal/drawer workflows.
- Make the default state immediately readable. Use a restrained neutral palette, one main accent, clear status colors, and hierarchy through spacing, borders, weight, and surface elevation rather than gradients or decoration.
- Keep the design system small. Add a token or primitive only when at least two screens need it.

## Workflow

### 1. Read the project

Check:

- the active frontend stack and available dependencies;
- existing theme names, storage keys, root selectors, and CSS variable names;
- existing shared `Button`, `Card`, `Table`, `Form`, `Modal`, `Toast`, `Badge`, and navigation primitives;
- the app's main density, viewport assumptions, sidebar width, header height, and common content widths;
- the current build, typecheck, lint, test, and screenshot or preview commands.

Before adding code, write down the current conventions that must remain compatible. If the project already has a token system, extend it instead of creating a parallel one.

### 2. Establish the visual language

Use this baseline unless the user supplies a different brand direction:

- **Mood:** quiet, professional, neutral, dependable, and operational.
- **Surface hierarchy:** page background → sidebar/header surface → card/table surface → elevated popover/modal surface.
- **Shape:** mostly `6–12px` radii; reserve larger radii for major cards or onboarding surfaces.
- **Borders:** use subtle 1px borders to separate regions; strengthen borders only for hover, focus, selected, or destructive states.
- **Density:** compact controls and tables, but preserve readable line height and comfortable click targets.
- **Typography:** system UI stack first; use `-apple-system`, `BlinkMacSystemFont`, `Segoe UI`, `Roboto`, `Helvetica Neue`, `Arial`, and a CJK fallback such as `Noto Sans SC`.
- **Icons:** use one consistent outline icon family such as Lucide; match icon size to control size and never use emoji as structural UI icons.
- **Motion:** short fades, slide/scale transitions, and restrained loading feedback; honor `prefers-reduced-motion`.

### 3. Define semantic tokens

Create or extend a single token contract. At minimum define:

```css
:root {
  --color-bg-base: ...;
  --color-bg-surface: ...;
  --color-bg-elevated: ...;
  --color-bg-muted: ...;
  --color-bg-subtle: ...;
  --color-border-default: ...;
  --color-border-muted: ...;
  --color-border-strong: ...;
  --color-text-primary: ...;
  --color-text-secondary: ...;
  --color-text-muted: ...;
  --color-text-inverse: ...;
  --color-accent: ...;
  --color-accent-hover: ...;
  --color-accent-muted: ...;
  --color-accent-foreground: ...;
  --color-success: ...;
  --color-success-muted: ...;
  --color-warning: ...;
  --color-warning-muted: ...;
  --color-error: ...;
  --color-error-muted: ...;
  --color-info: ...;
  --color-info-muted: ...;
  --shadow-sm: ...;
  --shadow-md: ...;
  --shadow-lg: ...;
}
```

Add stable aliases for legacy code when needed, for example `--color-primary: var(--color-accent)` and `--color-bg-card: var(--color-bg-surface)`. Keep state colors semantic: success means successful/healthy, warning means attention, error means failure/destructive, and info means neutral guidance.

Use a selector per theme, normally `[data-theme='light']`, `[data-theme='dark']`, or another short theme id. Import all theme files once from the global stylesheet, then switch only the root attribute. Do not duplicate component rules in every theme file.

### 4. Apply the Trace-style palette

The extracted baseline from this project is a neutral light theme named **草木灰**:

| Token | Baseline |
|---|---|
| page background | `#f8fafc` |
| surface/elevated | `#ffffff` |
| muted background | `#f1f5f9` |
| default border | `#e2e8f0` |
| strong border | `#cbd5e1` |
| primary text | `#1e293b` |
| secondary text | `#475569` |
| muted text | `#94a3b8` |
| accent | `#1e293b` |
| success | `#22c55e` |
| warning | `#f59e0b` |
| error | `#dc2626` |
| info | `#3b82f6` |

When a multi-theme selector is requested, provide restrained variants rather than seven unrelated designs. The current family is: **暗夜黑** (`dark`), **草木灰** (`light`), **落晖黄** (`cream`), **远山绿** (`mint`), **天空蓝** (`ocean`), **朱砂红** (`cinnabar`), and **烟墨紫** (`inkpurple`). Keep the same token names and component contrast rules across all variants.

### 5. Build the desktop shell

Use a stable layout pattern:

```text
window
├── sidebar: brand, primary navigation, grouped navigation, account/actions
└── main
    ├── header: breadcrumb/title, page actions, optional search/status
    └── content: toolbar → summary/stat cards → table/cards → pagination
```

Recommended starting values, adjusted to the product:

- sidebar: `220–280px` wide;
- top header: `48–64px` high;
- page padding: `20–32px` on desktop;
- common control height: `32–40px`;
- table row height: `40–52px` depending on content density;
- modal radius: `8–12px`; card radius: `8–12px`;
- keep primary content usable at approximately `1280px` wide and avoid forcing horizontal scroll for ordinary admin flows.

Use clear active navigation treatment: accent text or a low-opacity accent surface, not a heavy gradient. Keep the brand mark simple and avoid letting decorative animation compete with navigation.

### 6. Build reusable UI primitives

Implement or reuse these primitives before styling individual pages:

- **Button:** `primary`, `secondary`, `danger`, and `ghost`; include disabled/loading/focus states.
- **Card:** surface, border, optional title/subtitle/actions, consistent padding, optional hover elevation.
- **Form:** label, help/error text, input/select/textarea, switch/checkbox/radio, validation and focus states.
- **Table:** header, sortable state, empty/loading/error state, row hover, selection, pagination, overflow behavior.
- **Badge/Alert/Toast:** semantic status colors with text or icon support; do not rely on color alone.
- **Modal/Drawer:** clear title, scrollable body, stable footer actions, escape/overlay behavior, and focus handling.
- **Navigation:** active, hover, collapsed, disabled, and nested states with tooltips where labels disappear.
- **Theme switcher:** show previews only if multiple themes are a real product feature; otherwise keep the settings control simple.

Prefer utility classes that reference tokens, such as `bg-[var(--color-bg-surface)]`, rather than raw palette literals. Keep one-off styles local only when they express a true component-specific behavior.

### 7. Implement theme persistence

For React, use a small provider or hook with this behavior:

1. Read a validated theme id from a narrowly scoped `localStorage` key.
2. Fall back to the product default, normally `light` / 草木灰.
3. Apply `data-theme` to `document.documentElement` in an effect.
4. Persist only recognized theme ids when the user changes the theme.
5. Keep the default deterministic; do not let browser dark mode silently override an explicit saved choice.
6. If a `system` option is added, treat it as an explicit mode and resolve it separately from the named themes.

Keep theme state independent from page state so all screens and secondary windows use the same tokens. If the app renders separate windows, wrap each root consistently and ensure the global theme stylesheet is loaded for every entry point.

### 8. Verify the result

Run the project's existing typecheck/build/tests after the change. Then inspect at least:

- the primary light theme and every supported alternate theme;
- sidebar navigation, dashboard cards, a dense table, a form, a modal, a toast, and an empty/loading/error state;
- `1280×720`, `1440×900`, and a narrower desktop viewport;
- long Chinese/English labels, long URLs, large numbers, disabled controls, and selected rows;
- keyboard focus order, visible `:focus-visible`, tooltip/accessibility labels, and contrast;
- reduced-motion behavior and scrollbar treatment.

Fix clipping, low contrast, inconsistent spacing, hardcoded colors, and focus loss before delivery. Report any theme or screen that could not be verified.

## Completion checklist

- [ ] Existing stack and UI conventions were inspected and preserved.
- [ ] All visible colors map to semantic tokens or an intentional data-visualization color.
- [ ] Light and dark states remain readable; alternate themes do not change layout semantics.
- [ ] Sidebar, header, table, form, modal, toast, loading, empty, and error states are coherent.
- [ ] Controls have hover, active, disabled, loading, and keyboard-focus states.
- [ ] Theme persistence is validated and does not overwrite unrelated local storage.
- [ ] The layout works at normal desktop widths and handles overflow intentionally.
- [ ] Typecheck/build/tests and visual checks pass, or remaining limitations are reported.
