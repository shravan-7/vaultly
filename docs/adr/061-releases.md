# ADR 061 — Releases

**Status:** Accepted
**Date:** 2026-12-14
**Context:** Project-wide (Slice 6.7)
**Builds on:** ADR-056 (open source, DCO), ADR-057 (the images and stack)

## Context

Self-hosters need versions they can pin, images they can trust, notes that
tell them what to change before upgrading, and confidence that an upgrade
keeps their data.

## Decision

1. **Semantic versioning, tags `vX.Y.Z`.** A tag publishes a release; a tag
   with a suffix (`v1.3.0-rc.1`) publishes a pre-release. The guide pins an
   exact version; `latest` exists but is never recommended.
2. **Images on GHCR**, `ghcr.io/<owner>/vaultly-{api,worker,web}`, for
   linux/amd64 and linux/arm64. The Go images cross-compile (no emulation);
   the web image builds per platform.
3. **Signed, with an SBOM.** Each image carries BuildKit's SBOM and
   provenance attestations, and is signed by digest with cosign, keyless:
   the signature names the release workflow at the tag (Sigstore, the
   workflow's GitHub OIDC identity). No signing key to keep or leak.
4. **`CHANGELOG.md` in Keep a Changelog form is the release notes.** Each
   version's section opens with its breaking configuration changes. The
   release workflow publishes the tag's section and refuses a tag without
   one.
5. **Every pull request is checked for DCO sign-off** on its own commits;
   history from before going open source isn't.
6. **An upgrade test before each release** (`deploy/upgrade-test.sh FROM`):
   the previous release's images are started, data is written through the
   API (an account with a second factor, a workspace, a secret with
   history), this release's images replace them, and the data is read back.
   Since ADR-084, CI does this from every earlier release.
7. **Rollback means restoring the backup.** Migrations only go forward; the
   guide says to back up before upgrading and how to return to the previous
   release with that backup.

## Consequences

- The release workflow needs GitHub Actions and `packages: write`; on a
  public repository both are free.
- Before going public (ADR-056 decision 10): a full-history gitleaks scan,
  and GitHub private vulnerability reporting enabled (it's offered for public
  repositories).
- The web image's arm64 build runs under QEMU in CI, which is slow but
  avoids shipping native modules built for the wrong architecture.
