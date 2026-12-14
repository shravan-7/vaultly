# ADR 005 — Free Plan: No Credit Card Required

**Status:** Superseded by ADR-056 (open source, no plans)
**Date:** 2026-05-16
**Context:** Product

## Context

The original plan was for the free tier to require a credit card upfront (Stripe Setup Intent — card stored but not charged). This was reconsidered during the Q&A phase.

## Decision

The free plan requires **no credit card and no billing information**.

## Alternatives Considered

### Free plan with card required (Stripe Setup Intent)

- **Pros:** Reduces abuse and throwaway accounts; makes conversion to paid easier (card already on file).
- **Cons:** Significantly increases signup friction — many developers abandon signup when asked for a card for a free tier; requires a live Stripe integration even for v1; adds substantial implementation complexity (Stripe Elements, Setup Intents, webhook handling) that distracts from the core Go learning goals of this project.

## Rationale

- Removing the card requirement reduces signup friction and lets developers evaluate the product immediately.
- The billing UI (plan comparison page, upgrade CTA, usage bars) is built in v1 as a placeholder — no live Stripe processing.
- Live billing is explicitly deferred to post-v1, at which point a proper Stripe Payment Intent or Setup Intent flow can be implemented with full attention.
- For a learning project, this simplification lets the developer focus on the Go backend patterns (encryption, RBAC, WebSockets) rather than Stripe integration.

## Consequences

- The `settings/billing` page and upgrade CTA are display-only in v1.
- No `stripe_customer_id` or payment method fields in the database schema for v1.
- A future ADR will document the Stripe integration when billing is implemented.
