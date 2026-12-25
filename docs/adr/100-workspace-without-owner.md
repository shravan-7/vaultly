# ADR 100 — Handing over a workspace whose owner is gone

**Status:** Accepted
**Date:** 2026-12-25
**Context:** API Service / Operations
**Builds on:** ADR-042 (members), ADR-064 (operator commands), ADR-071 (instance administration), ADR-099 (disabled accounts)

## Context

Only a workspace's owner can hand it over. When they've left without doing so, lost their account or been
disabled, nobody can make admins, set the IP allowlist or delete the workspace. The way out was SQL by hand.

## Decision

1. **`migrate transfer-workspace -workspace <address> -to <email>`** makes one of the workspace's members its
   owner. It's for whoever runs the server, like the commands that reset two-factor and clear an allowlist: it
   shows what will happen and asks for the address to be typed back.
2. **Any member will do**, not only an admin as when an owner hands over: there may be no admin left. It refuses
   service accounts, people outside the workspace and disabled accounts.
3. **The old owner becomes an admin**, as in any transfer. The new one can remove them. Their open invites to be
   an admin end.
4. **The workspace's audit log names the command**, and the new owner is told in the app. If they have no second
   factor, they're asked to set one up before anything else, as every owner is.
5. **The admin area shows which workspaces someone owns**, and says so before disabling them.

## Why not a button in the admin area

An instance admin manages accounts and can open no workspace (ADR-071). With a button, they could make a member's
account theirs to use, or take part in one workspace and give themselves the rest of it. Whoever can run the
command already holds the database and the master key, so it gives them nothing new.
