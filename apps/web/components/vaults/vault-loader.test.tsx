import { beforeEach, expect, test, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { refreshTopics } from "@/lib/live/topics";
import { WORKSPACES_QUERY_KEY, workspaceScopedKey } from "@/lib/workspace/resolve";

const get = vi.hoisted(() => vi.fn());
const list = vi.hoisted(() => vi.fn());
vi.mock("@/services/vaults", () => ({ vaultService: { get } }));
vi.mock("@/services/workspaces", () => ({ workspaceService: { list } }));
vi.mock("@/lib/auth", () => ({ useSession: () => ({ isAuthenticated: true }) }));

import { VaultLoader } from "./vault-loader";

const VAULT = { id: "v1", workspaceId: "w1", name: "Production", access: "full" };
let client: QueryClient;

beforeEach(() => {
  get.mockReset().mockResolvedValue(VAULT);
  list.mockReset().mockResolvedValue({ data: [{ id: "w1", name: "Acme", role: "owner" }] });
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
});

async function halfFilledForm() {
  render(
    <QueryClientProvider client={client}>
      <VaultLoader vaultId="v1">{() => <input aria-label="Label" />}</VaultLoader>
    </QueryClientProvider>,
  );
  const input = await screen.findByLabelText("Label");
  fireEvent.change(input, { target: { value: "half typed" } });
}

const failed = (key: readonly unknown[]) => () =>
  expect(client.getQueryState(key)?.status).toBe("error");

// Live updates (Slice 10.5) load these again while someone is typing.
test("a failed reload after someone else's change keeps the form", async () => {
  await halfFilledForm();
  get.mockRejectedValue(new Error("429"));
  list.mockRejectedValue(new Error("503"));
  refreshTopics(client, "w1", ["secrets", "members"]);
  await waitFor(failed(workspaceScopedKey("w1", "vaults", "detail", "v1")));
  await waitFor(failed(WORKSPACES_QUERY_KEY));
  expect(screen.getByLabelText("Label")).toHaveValue("half typed");
});

test("the first load failing says so", async () => {
  get.mockRejectedValue(new Error("503"));
  render(
    <QueryClientProvider client={client}>
      <VaultLoader vaultId="v1">{() => <p>open</p>}</VaultLoader>
    </QueryClientProvider>,
  );
  expect(await screen.findByText(/Couldn.t load this vault/)).toBeVisible();
});
