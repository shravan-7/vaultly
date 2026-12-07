import { AxiosHeaders } from "axios";
import { describe, expect, it } from "vitest";
import { requestWorkspaceId } from "./resolve";

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const withHeader = (url: string) => ({ url, headers: new AxiosHeaders({ "X-Workspace-ID": A }) });

// Which workspace a 403 workspace_access_denied was about (Slice 2.6): the
// wrong answer would drop a workspace the user still belongs to.
describe("requestWorkspaceId", () => {
  it("uses the path for /workspaces/{id} routes, even when the header names another", () => {
    expect(requestWorkspaceId(withHeader(`/workspaces/${B}/members/${A}/role`))).toBe(B);
    expect(requestWorkspaceId(withHeader(`/workspaces/${B}/leave`))).toBe(B);
    expect(requestWorkspaceId(withHeader(`/workspaces/${B}`))).toBe(B);
    expect(requestWorkspaceId(withHeader(`/workspaces/${B}?x=1`))).toBe(B);
  });

  it("uses the header for workspace-scoped routes", () => {
    expect(requestWorkspaceId(withHeader("/vaults"))).toBe(A);
    expect(requestWorkspaceId(withHeader("/workspaces"))).toBe(A);
  });

  it("is null when neither names a workspace", () => {
    expect(requestWorkspaceId({ url: "/vaults", headers: new AxiosHeaders() })).toBeNull();
  });
});
