import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ShareLinkDetail, ShareView } from "@/types";

const detail = vi.fn();
vi.mock("@/lib/shares/hooks", () => ({
  useShareLinkDetail: () => ({
    data: detail(),
    isPending: false,
    isLoadingError: false,
    refetch: vi.fn(),
  }),
  useRevokeShareLink: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));
const views = vi.fn();
vi.mock("@/services/shares", () => ({ shareService: { views: (...a: unknown[]) => views(...a) } }));

import { ShareLinkSheet } from "./share-link-sheet";
import { viewsLabel } from "./share-link-list";

const view = (n: number): ShareView => ({
  id: `view-${n}`,
  viewedAt: "2026-12-05T14:15:00Z",
  ip: `203.0.113.${n}`,
  browser: "Firefox on Linux",
  userAgent: "Mozilla/5.0 Firefox/130.0",
});

const link = (over: Partial<ShareLinkDetail> = {}): ShareLinkDetail => ({
  id: "l1",
  secretId: "s1",
  vaultId: "v1",
  secretLabel: "Prod DB",
  versionNumber: 2,
  passwordProtected: true,
  maxViews: 5,
  viewCount: 1,
  state: "active",
  expiresAt: "2026-12-06T14:15:00Z",
  revokedAt: null,
  createdBy: "u1",
  createdAt: "2026-12-05T10:00:00Z",
  lastViewedAt: "2026-12-05T14:15:00Z",
  notifyOnView: true,
  recipient: "Dana",
  views: [view(1)],
  nextCursor: "",
  ...over,
});

describe("viewsLabel", () => {
  it("shows used and allowed views, or just the count when unlimited", () => {
    expect(viewsLabel({ viewCount: 3, maxViews: 5 })).toBe("3 of 5 views");
    expect(viewsLabel({ viewCount: 1, maxViews: null })).toBe("1 view");
    expect(viewsLabel({ viewCount: 0, maxViews: null })).toBe("0 views");
  });
});

describe("ShareLinkSheet", () => {
  beforeEach(() => {
    detail.mockReset();
    views.mockReset();
  });

  it("shows the link's settings and who opened it", () => {
    detail.mockReturnValue(link());
    render(<ShareLinkSheet id="l1" onClose={vi.fn()} />);
    expect(screen.getByText("1 / 5")).toBeInTheDocument();
    expect(screen.getByText("required")).toBeInTheDocument();
    expect(screen.getByText("203.0.113.1")).toBeInTheDocument();
    expect(screen.getByText("Firefox on Linux")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Revoke link" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Show older views" })).not.toBeInTheDocument();
  });

  it("says so when nobody has opened it, and offers no revoke once it ended", () => {
    detail.mockReturnValue(link({ views: [], viewCount: 0, lastViewedAt: null, state: "revoked" }));
    render(<ShareLinkSheet id="l1" onClose={vi.fn()} />);
    expect(screen.getByText("Nobody has opened this link yet.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Revoke link" })).not.toBeInTheDocument();
  });

  it("loads older views by cursor until there are no more", async () => {
    detail.mockReturnValue(link({ nextCursor: "c1" }));
    views.mockResolvedValue({ views: [view(2)], nextCursor: "" });
    render(<ShareLinkSheet id="l1" onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Show older views" }));
    await waitFor(() => expect(screen.getByText("203.0.113.2")).toBeInTheDocument());
    expect(views).toHaveBeenCalledWith("l1", "c1");
    expect(screen.queryByRole("button", { name: "Show older views" })).not.toBeInTheDocument();
  });
});
