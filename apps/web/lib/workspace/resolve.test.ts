import { AxiosHeaders } from "axios";
import { QueryObserver } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";
import { queryClient } from "@/lib/query-client";
import { toast } from "@/components/app/toast";
import type { Workspace } from "@/types";
import {
  WORKSPACES_QUERY_KEY,
  forgetWorkspace,
  markGoing,
  noticeLost,
  onWorkspaceRefusal,
  requestWorkspaceId,
  workspaceScopedKey,
} from "./resolve";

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

describe("onWorkspaceRefusal", () => {
  it("asks once whether a vault is still open, without repeating what was refused", async () => {
    const vault = workspaceScopedKey(A, "vaults", "detail", "v1");
    let open = true;
    let asked = 0;
    const observers = [
      new QueryObserver(queryClient, {
        queryKey: vault,
        // Slower than the refusal, which used to cancel it and start over.
        queryFn: async () => {
          const access = open ? "granted" : "none";
          await new Promise((done) => setTimeout(done, 20));
          return access;
        },
      }),
      new QueryObserver(queryClient, {
        queryKey: [...vault, "secrets"],
        retry: false,
        queryFn: async () => {
          asked += 1;
          await new Promise((done) => setTimeout(done, 1));
          if (open) return [];
          onWorkspaceRefusal("vault_access_denied", A);
          throw new Error("refused");
        },
      }),
    ];
    const stop = observers.map((o) => o.subscribe(() => {}));
    await vi.waitFor(() => expect(queryClient.getQueryData(vault)).toBe("granted"));

    open = false;
    void queryClient.invalidateQueries({ queryKey: vault });
    await vi.waitFor(() => expect(queryClient.getQueryData(vault)).toBe("none"));
    expect(asked).toBe(2);
    stop.forEach((s) => s());
    queryClient.clear();
  });
});

// Which news comes first is chance: a refused request, or a list without the
// workspace. Either way it's said, once.
describe("losing a workspace", () => {
  const acme = { id: A, name: "Acme" } as Workspace;
  const other = { id: B, name: "Other" } as Workspace;
  const start = () => {
    queryClient.setQueryData(WORKSPACES_QUERY_KEY, { data: [acme, other] });
    return vi.spyOn(toast, "error").mockReturnValue(undefined as never);
  };

  it("is said once when the list shows it first", () => {
    const said = start();
    noticeLost([other]);
    noticeLost([other]);
    forgetWorkspace(A);
    expect(said.mock.calls).toEqual([["You no longer have access to Acme"]]);
    vi.restoreAllMocks();
    queryClient.clear();
  });

  it("isn't said of one the reader is leaving, or the first time a list loads", () => {
    const said = start();
    markGoing(A, true);
    noticeLost([other]);
    markGoing(A, false);
    queryClient.clear();
    noticeLost([other]);
    expect(said).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });
});
