import { beforeEach, describe, expect, it } from "vitest";
import {
  clearPendingInvite,
  pendingInviteRef,
  readPendingInvite,
  storePendingInvite,
  storePendingInviteId,
} from "./pending-invite";

describe("pending invite", () => {
  beforeEach(() => sessionStorage.clear());

  it("keeps a link's token as it is", () => {
    storePendingInvite("abc123");
    expect(pendingInviteRef(readPendingInvite())).toEqual({ token: "abc123" });
  });

  it("names an invite from a notification by its id", () => {
    storePendingInviteId("0b0e7f0a-0000-4000-8000-000000000001");
    expect(pendingInviteRef(readPendingInvite())).toEqual({
      inviteId: "0b0e7f0a-0000-4000-8000-000000000001",
    });
    clearPendingInvite();
    expect(readPendingInvite()).toBe("");
  });
});
