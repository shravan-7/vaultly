# Design

## Theme Strategy

**Dark-first** — Optimized for the environments engineers work in: terminals, IDEs, dim rooms. Light theme available as an option, but dark is the primary expression.

**Scene sentence:** A security engineer glancing at audit logs on a 27-inch monitor at 11pm in a dim room needs to read error states instantly without eye strain.

This is not "dark because it looks cool" — it's dark because that's the physical context of use.

## Color Palette

**Strategy:** Restrained — tinted neutrals + one accent used sparingly (≤10% of surface).

### OKLCH Values

| Role | Light (OKLCH) | Dark (OKLCH) | Usage |
|------|--------------|--------------|-------|
| **bg-primary** | 98% 0 0 | 15% 0 0 | Main surface |
| **bg-secondary** | 94% 0 0 | 20% 0 0 | Cards, panels |
| **bg-tertiary** | 90% 0 0 | 25% 0 0 | Nested elements, borders |
| **fg-primary** | 20% 0 0 | 95% 0 0 | Body text |
| **fg-secondary** | 45% 0 0 | 70% 0 0 | Secondary text, metadata |
| **fg-tertiary** | 60% 0 0 | 50% 0 0 | Disabled, placeholders |
| **border** | 85% 0 0 | 30% 0 0 | Dividers, borders |
| **border-subtle** | 90% 0 0 | 25% 0 0 | Inner borders |

### Accent Color: Emerald

| Role | OKLCH | Usage |
|------|-------|-------|
| **accent** | 65% 0.15 160 | Primary actions, links, active states |
| **accent-hover** | 60% 0.18 160 | Hover states |
| **accent-active** | 55% 0.20 160 | Active/pressed states |
| **accent-subtle** | 65% 0.15 160 / 0.15 opacity | Backgrounds, highlights |

**Why emerald:** Signals security, encryption, cryptography directly. Memorable for a secrets platform. Avoids the indigo SaaS cliché.

### Semantic Colors

| Role | OKLCH (Dark) | Usage |
|------|-------------|-------|
| **success** | 70% 0.18 145 | Success states, approved access |
| **warning** | 75% 0.15 85 | Expiry warnings, caution |
| **error** | 65% 0.20 25 | Errors, revoked access, failed operations |
| **info** | 65% 0.15 220 | Informational notes |

**Never use semantic colors as decorative gradients.** State is communicated through color + icon + label.

### Absolute Bans

- No `#000` or `#fff` — tint toward the hue
- No gradient text (`background-clip: text`)
- No gradient buttons or decorative gradients
- No side-stripe borders >1px as colored accents
- No glassmorphism as default backdrop

## Typography

**Font stack:** Geist Sans (primary), Geist Mono (code, values)

Geist is already in use — clean, technical, performant. No change needed.

### Scale

| Step | Size | Line-height | Weight | Usage |
|------|------|-------------|--------|-------|
| **xs** | 12px | 16px | 400 | Labels, captions |
| **sm** | 14px | 20px | 400 | Secondary text |
| **base** | 16px | 24px | 400 | Body text |
| **md** | 16px | 24px | 500 | Emphasized body |
| **lg** | 18px | 28px | 500 | Small headings |
| **xl** | 20px | 28px | 600 | Section headings |
| **2xl** | 24px | 32px | 600 | Page headings |
| **3xl** | 32px | 40px | 600 | Hero headings |

**Line length:** Cap body text at 65-75ch for readability.

**Hierarchy:** Use scale + weight contrast. Avoid flat scales where adjacent steps differ by <1.25 ratio.

### Mono Usage

Use Geist Mono for:
- Secret values (when revealed)
- API keys, tokens, hashes
- Code snippets, command examples
- Timestamps, IDs

## Spacing & Layout

**Base unit:** 4px. All spacing derives from multiples of 4.

| Token | Value | Usage |
|-------|-------|-------|
| **1** | 4px | Tight spacing |
| **2** | 8px | Icon-text gap |
| **3** | 12px | Compact padding |
| **4** | 16px | Default padding, gap |
| **6** | 24px | Section spacing |
| **8** | 32px | Major sections |
| **12** | 48px | Page margins |

**Rhythm:** Vary spacing for hierarchy. Same padding everywhere is monotony. Use tighter spacing inside components, looser between sections.

**Layout patterns:**
- Don't wrap everything in containers
- Cards are the lazy answer — use only when truly the best affordance
- Nested cards are always wrong
- Sidebars: 240px default, 280px expanded

## Elevation & Borders

**Strategy:** Minimal elevation. Dark theme uses value differences, not drop shadows.

| Level | Border | Background (Dark) | Usage |
|-------|--------|------------------|-------|
| **base** | none | bg-primary | Main surface |
| **raised** | border | bg-secondary | Cards, panels |
| **floating** | border + shadow-sm | bg-secondary | Modals, dropdowns |

**Shadows (Dark theme only):**
- `shadow-sm`: Subtle depth for floating elements
- `shadow-md`: Deeper elevation for toasts, popovers

**Never use shadows in light theme** — value differences handle depth.

## Components

### Buttons

| Variant | Style | Usage |
|---------|-------|-------|
| **Primary** | bg-accent, text-white | Main actions (create, approve, save) |
| **Secondary** | border, text-primary | Cancel, go back |
| **Ghost** | transparent, text-primary | Tertiary actions, icon buttons |
| **Destructive** | bg-error, text-white | Delete, revoke, remove |

**States:** All buttons have visible hover, active, focus states. Focus rings use accent color at 50% opacity.

**Radius:** 6px for buttons, 8px for inputs, 4px for tags/chips.

### Form Elements

**Inputs:** Border on bg-secondary. Focus state: border-accent + subtle accent background.

**Labels:** sm size, fg-secondary, positioned above input.

**Error text:** Below input, error color, specific message.

**Validation:** Real-time feedback. Success tick for valid fields.

### Status Indicators

**Status is never color alone.** Always combine:
- Color (semantic)
- Icon (dot, check, x, alert)
- Label (text)

**States:**
- Active: success color + check + "Active"
- Expired: warning color + clock + "Expired"
- Revoked: error color + x + "Revoked"
- Pending: info color + dots + "Pending"

### Tables

**Headers:** Left-aligned, fg-secondary, sm size.

**Rows:** Border-bottom on hover. Sticky header for long tables.

**Actions:** Trailing column, ghost buttons.

**Density:** Default row height 48px. Compact option at 36px.

### Modals

**Never the first thought.** Exhaust inline/progressive alternatives first.

When needed:
- 480px max width (standard), 600px (wide)
- Header with title + close button
- Footer with actions (right-aligned, primary first)
- Trap focus, close on Escape

### Toasts

**Position:** Bottom-right, stacked upward.

**Variants:** Success, error, info. Each with icon + message.

**Duration:** 4s auto-dismiss, 8s for errors.

**Action toasts:** Include button for undo or related action.

## Motion

**Energy:** Subtle — functional transitions + micro-interactions.

**Principles:**
- Don't animate CSS layout properties
- Ease out with exponential curves (ease-out-quart, quint, expo)
- No bounce, no elastic
- Respect `prefers-reduced-motion`

**Transitions:**
- Hover lifts: 150ms ease-out
- Modal fade: 200ms ease-out-quart
- Toast slide: 250ms ease-out-quint
- Page transitions: 300ms ease-out-quint

**Micro-interactions:**
- Button hover: Subtle lift (translateY -1px)
- Input focus: Border color transition + background shift
- Loading: Subtle pulse on opacity
- Connection status: Pulse animation on active indicator

**Entry animations:** Staggered reveals for lists (50ms delay between items). No ambitious staging — just subtle ordering.

## Icons

**Style:** Outline icons, 1.5px stroke. Filled icons only for active states.

**Size:** 16px (default), 20px (large), 14px (dense).

**Sources:** Lucide or Phosphor icon sets. Consistent stroke width across all icons.

**Usage:**
- Always paired with text for actions
- Standalone icons must have aria-label
- Color inherits from text color

## Responsive

**Breakpoints:**
- Mobile: < 640px
- Tablet: 640px - 1024px
- Desktop: > 1024px

**Mobile adaptations:**
- Collapsed sidebar (hamburger menu)
- Stacked layouts (no side-by-side)
- Touch-friendly tap targets (min 44x44px)
- Simplified tables (card view or horizontal scroll)

**Desktop optimizations:**
- Hover states available
- Denser information layout
- Keyboard navigation primary

## Accessibility

**WCAG 2.1 AA** target compliance.

**Contrast:**
- Normal text: 4.5:1 minimum
- Large text (18px+): 3:1 minimum
- UI components: 3:1 minimum against background

**Focus:**
- Visible focus indicator on all interactive elements
- Focus ring: 2px solid, accent color at 50% opacity
- Focus order follows logical reading flow
- Modals trap focus appropriately

**Keyboard:**
- All actions available without mouse
- Shortcuts documented in settings
- Escape closes modals, dropdowns
- Tab/Shift+Tab navigation

**Reduced motion:**
- Respect `prefers-reduced-motion` media query
- Disable entry animations, staggered reveals
- Keep essential transitions (state changes) under 200ms

**Color blindness:**
- Status indicators work without color
- Don't rely on color alone for meaning
- Combine color with icons, labels, patterns

**Screen readers:**
- Semantic HTML (nav, main, article, section)
- ARIA labels for custom components
- Live regions for toasts, notifications
- alt text for all images

## References

**Linear** — Primary inspiration for:
- Surgical efficiency, minimal chrome
- Information-forward layout
- Keyboard-first interactions
- Subtle motion, no decorative animation

**Anti-patterns to avoid:**
- Hero metric templates (big number, gradient accent)
- Identical card grids with icon + heading + text
- Gradient text, gradient buttons used decoratively
- Glassmorphism as default backdrop
- Overly playful animations, bounce effects
