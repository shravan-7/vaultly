import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { IpGate } from "./ip-gate";

const state = vi.hoisted(() => ({ path: "/vaults", ipAllowed: false as boolean | undefined }));
vi.mock("@/lib/navigation", () => ({ usePathname: () => state.path }));
vi.mock("@/lib/workspace/hooks", () => ({
  useCurrentWorkspace: () => ({
    current: { name: "Acme", ipAllowed: state.ipAllowed },
    refetch: vi.fn(),
    isFetching: false,
  }),
}));

const shown = () => {
  render(<IpGate>the page</IpGate>);
  return screen.queryByText("the page") !== null;
};

describe("IpGate (Slice 12.3)", () => {
  beforeEach(() => Object.assign(state, { path: "/vaults", ipAllowed: false }));

  it("replaces a page of a workspace that is closed to this address", () => {
    expect(shown()).toBe(false);
    expect(screen.getByRole("heading").textContent).toBe("Not available from this network");
  });
  it("leaves the account and the workspace list open", () => {
    state.path = "/settings/security";
    expect(shown()).toBe(true);
  });
  it("shows the page when the address is allowed, or the API doesn't say", () => {
    state.ipAllowed = undefined;
    expect(shown()).toBe(true);
  });
});
