import { beforeEach, expect, it, vi } from "vitest";
import { authStore } from "@/lib/auth/store";
import { rememberSignIns, requireSession, skipIfSignedIn } from "./session";

const answer = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>();
const json = (status: number, data?: unknown) =>
  Promise.resolve(new Response(JSON.stringify({ data }), { status }));
const hrefOf = async (going: Promise<void>) => {
  const thrown: unknown = await going.then(
    () => undefined,
    (err: unknown) => err,
  );
  return (thrown as { options?: { href?: string } } | undefined)?.options?.href;
};

rememberSignIns();

beforeEach(() => {
  vi.stubGlobal("fetch", answer);
  answer.mockReset();
  authStore.getState().clearSession();
  localStorage.clear();
});

it("asks to sign in and remembers the page", async () => {
  answer.mockImplementation(() => json(401));
  expect(await hrefOf(requireSession("/vaults?sort=name"))).toBe(
    "/signin?next=%2Fvaults%3Fsort%3Dname",
  );
  expect(await hrefOf(requireSession("/dashboard"))).toBe("/signin");
});

it("lets the page open when there's a session, asking once", async () => {
  answer.mockImplementation((url) =>
    url.endsWith("/users/me") ? json(200, { id: "u1" }) : json(200, { accessToken: "t" }),
  );
  await Promise.all([requireSession("/vaults"), requireSession("/vaults")]);
  await requireSession("/trash");
  expect(answer).toHaveBeenCalledTimes(2);
  expect(authStore.getState().user).toEqual({ id: "u1" });
});

it("lets the refresh finish when the page is left meanwhile", async () => {
  answer.mockImplementation(() => json(401));
  await hrefOf(requireSession("/vaults"));
  expect(answer.mock.lastCall?.[1]).toMatchObject({ keepalive: true });
});

it("opens the page when the API can't be reached: the shell keeps asking", async () => {
  answer.mockRejectedValue(new TypeError("offline"));
  expect(await hrefOf(requireSession("/vaults"))).toBeUndefined();
});

it("asks nothing on the sign-in page of a browser nobody signed in with", async () => {
  await skipIfSignedIn("");
  expect(answer).not.toHaveBeenCalled();
});

it("sends someone signed in on from sign-in, only within the site", async () => {
  authStore.getState().setSession("t", { id: "u1" } as never);
  expect(await hrefOf(skipIfSignedIn("?next=/invite"))).toBe("/invite");
  expect(await hrefOf(skipIfSignedIn("?next=//evil.test"))).toBe("/dashboard");
});
