import { QueryClientProvider, useQuery } from "@tanstack/react-query";
import { render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { WorkspaceFromLink } from "@/components/app/workspace-from-link";
import { queryClient } from "@/lib/query-client";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { resolveWorkspaceId } from "@/lib/workspace/resolve";
import { useWorkspaceStore } from "@/lib/workspace/store";

const nav = vi.hoisted(() => ({ search: "", replace: vi.fn() }));
const list = vi.hoisted(() => vi.fn());
const said = vi.hoisted(() => ({ info: vi.fn(), error: vi.fn(), success: vi.fn() }));

vi.mock("@/lib/navigation", () => {
  const router = { replace: nav.replace };
  return {
    useRouter: () => router,
    usePathname: () => "/access-requests",
    useSearchParams: () => new URLSearchParams(nav.search),
  };
});
vi.mock("@/lib/auth", () => ({ useSession: () => ({ isAuthenticated: true }) }));
vi.mock("@/services/workspaces", () => ({ workspaceService: { list } }));
vi.mock("@/components/app/toast", () => ({ toast: said }));

const [A, B] = [
  { id: "a", name: "Acme" },
  { id: "b", name: "Beta" },
];

/** Notes which workspace each of its requests is sent for, by key. */
const sent: [unknown, string | null][] = [];
function Page() {
  const { current } = useCurrentWorkspace();
  const queryKey = workspaceScopedKey(current?.id, "things");
  useQuery({
    queryKey,
    queryFn: () => {
      sent.push([queryKey[1], resolveWorkspaceId()]);
      return null;
    },
    enabled: !!current,
  });
  return null;
}

const open = (search: string) => {
  nav.search = search;
  const ui = () => (
    <QueryClientProvider client={queryClient}>
      <WorkspaceFromLink />
      <Page />
    </QueryClientProvider>
  );
  const view = render(ui());
  return () => view.rerender(ui());
};

beforeEach(() => {
  list.mockResolvedValue({ data: [A, B] });
  useWorkspaceStore.setState({ workspaceId: "a", linkedId: null });
});
afterEach(() => {
  queryClient.clear();
  sent.length = 0;
  vi.clearAllMocks();
});

test("switches to the link's workspace, says so and cleans the address", async () => {
  open("workspace=b&status=pending");
  await waitFor(() =>
    expect(nav.replace).toHaveBeenCalledWith("/access-requests?status=pending", { scroll: false }),
  );
  expect(useWorkspaceStore.getState()).toMatchObject({ workspaceId: "b", linkedId: null });
  expect(said.info).toHaveBeenCalledWith("Switched to Beta");
  // Nothing was asked for the workspace they were in, or kept under its name.
  await waitFor(() => expect(sent).toEqual([["b", "b"]]));
});

test("a workspace that isn't theirs changes nothing, and says so", async () => {
  open("workspace=elsewhere");
  await waitFor(() => expect(said.error).toHaveBeenCalledTimes(1));
  expect(useWorkspaceStore.getState()).toMatchObject({ workspaceId: "a", linkedId: null });
  expect(nav.replace).toHaveBeenCalledWith("/access-requests", { scroll: false });
  await waitFor(() => expect(sent).toEqual([["a", "a"]]));
});

test("after that the switcher has the say", async () => {
  const rerender = open("workspace=b");
  await waitFor(() => expect(nav.replace).toHaveBeenCalled());
  nav.search = "";
  useWorkspaceStore.getState().setWorkspace("a");
  rerender();
  expect(resolveWorkspaceId()).toBe("a");
  expect(said.info).toHaveBeenCalledTimes(1);
});

test("without a link nothing happens", async () => {
  open("");
  await waitFor(() => expect(sent).toEqual([["a", "a"]]));
  expect(nav.replace).not.toHaveBeenCalled();
  expect(said.info).not.toHaveBeenCalled();
});
