import { describe, expect, it } from "vitest";
import type { AppNotification, NotificationData, NotificationKind } from "@/services/notifications";
import { describeNotification } from "./describe";

const make = (kind: NotificationKind, data: NotificationData = {}): AppNotification => ({
  id: "n1",
  kind,
  workspace: { id: "w1", name: "Acme" },
  data,
  createdAt: "2026-12-22T10:00:00Z",
  readAt: null,
});

describe("describeNotification", () => {
  it("names the requester, falling back to their email", () => {
    const base = { vaultName: "Production", personEmail: "ada@example.com" };
    expect(describeNotification(make("access_requested", base)).title).toBe(
      "ada@example.com asked for access to Production",
    );
    expect(
      describeNotification(make("access_requested", { ...base, personName: "Ada" })).title,
    ).toBe("Ada asked for access to Production");
  });

  it("leads an approval to the vault and a refusal to the requests, with its reason", () => {
    const data = { vaultId: "v1", vaultName: "Production" };
    const approved = describeNotification(
      make("access_decided", { ...data, decision: "approved" }),
    );
    expect(approved).toEqual({
      title: "Your request for Production was approved",
      detail: "",
      href: "/vaults/v1",
    });
    const rejected = describeNotification(
      make("access_decided", { ...data, decision: "rejected", reason: "Ask Bo" }),
    );
    expect(rejected.detail).toBe("Ask Bo");
    expect(rejected.href).toBe("/access-requests");
  });

  it("tells ending from ended", () => {
    const data = { vaultId: "v1", vaultName: "Production", expiresAt: "2026-12-22T10:00:00Z" };
    expect(describeNotification(make("access_expiring", data)).title).toContain("ends soon");
    const ended = describeNotification(make("access_expiring", { ...data, ended: true }));
    expect(ended.title).toContain("has ended");
    expect(ended.detail).toMatch(/^Ended /);
  });

  it("links a secret inside its vault", () => {
    const n = make("secret_expiring", { vaultId: "v1", vaultName: "Production", secretId: "s1" });
    expect(describeNotification(n).href).toBe("/vaults/v1/secrets/s1");
  });

  it("names the workspace for invitations and role changes", () => {
    expect(
      describeNotification(make("workspace_invited", { personName: "Bo", role: "viewer" })),
    ).toEqual({ title: "Bo invited you to Acme", detail: "Role: viewer", href: "/invite" });
    expect(
      describeNotification(
        make("role_changed", { personName: "Bo", role: "admin", previousRole: "member" }),
      ),
    ).toMatchObject({
      title: "Your role in Acme is now admin",
      detail: "It was member · changed by Bo",
    });
  });

  it("leads to the webhook that was turned off", () => {
    const n = make("webhook_disabled", { webhookId: "h1", webhookName: "Deploys" });
    expect(describeNotification(n)).toMatchObject({
      title: "The webhook Deploys was turned off",
      href: "/settings/webhooks/h1",
    });
  });

  it("says an invitation has expired", () => {
    const at = (expiresAt: string) =>
      describeNotification(make("workspace_invited", { role: "viewer", expiresAt })).detail;
    expect(at("2020-01-01T00:00:00Z")).toContain("expired ");
    expect(at("2999-01-01T00:00:00Z")).toContain("expires ");
  });

  it("survives a kind it doesn't know", () => {
    expect(describeNotification(make("later" as NotificationKind)).title).toBe("Something changed");
  });
});
