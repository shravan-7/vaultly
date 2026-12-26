import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { readEvents, startLiveStream } from "./stream";

const auth = vi.hoisted(() => ({
  ensureValidAccessToken: vi.fn(async () => "token-1"),
  refreshAccessToken: vi.fn(async () => "token-2"),
}));
vi.mock("@/lib/auth/refresh", () => auth);

/** A stream the test writes to and ends. */
function stream() {
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  const body = new ReadableStream<Uint8Array>({ start: (c) => void (controller = c) });
  return {
    response: new Response(body, { status: 200 }),
    send: (text: string) => controller.enqueue(new TextEncoder().encode(text)),
    end: () => controller.close(),
  };
}
const refusal = (status: number, code: string) =>
  new Response(JSON.stringify({ error: { code } }), { status });

const READY = "event: ready\ndata: {}\n\n";
const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>();
const on = { onOpen: vi.fn(), onChange: vi.fn(), onRefused: vi.fn() };
let stop: (() => void) | undefined;
const start = () => (stop = startLiveStream({ workspaceId: "w1", ...on }));
const tick = (ms = 0) => vi.advanceTimersByTimeAsync(ms);
const setVisibility = (state: DocumentVisibilityState) => {
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
  document.dispatchEvent(new Event("visibilitychange"));
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  stop?.();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  fetchMock.mockReset();
  for (const fn of Object.values(on)) fn.mockReset();
  auth.refreshAccessToken.mockClear();
});

test("reads events split anywhere, and skips heartbeats", async () => {
  const s = stream();
  s.send("event: rea");
  s.send('dy\ndata: {}\n\n: still here\n\nevent: change\ndata: {"topics":["é"]}\n');
  s.send("\n");
  s.end();
  const got = [];
  for await (const e of readEvents(s.response.body as ReadableStream<Uint8Array>)) got.push(e);
  expect(got).toEqual([
    { name: "ready", data: "{}" },
    { name: "", data: "" },
    { name: "change", data: '{"topics":["é"]}' },
  ]);
});

test("authenticates like any request, and passes on the topics", async () => {
  const s = stream();
  fetchMock.mockResolvedValue(s.response);
  start();
  s.send(READY + 'event: change\ndata: {"topics":["vaults",3]}\n\n');
  await tick();
  expect(fetchMock.mock.calls[0]?.[0]).toMatch(/\/events$/);
  expect(fetchMock.mock.calls[0]?.[1].headers).toMatchObject({
    Authorization: "Bearer token-1",
    "X-Workspace-ID": "w1",
  });
  expect(on.onOpen.mock.calls).toEqual([[true]]);
  expect(on.onChange).toHaveBeenCalledWith(["vaults"]);
});

test("comes back after the API ends it, saying changes may have been missed", async () => {
  const first = stream();
  const second = stream();
  fetchMock.mockResolvedValueOnce(first.response).mockResolvedValueOnce(second.response);
  start();
  first.send(READY);
  first.end();
  await tick(1_000);
  second.send(READY);
  await tick();
  expect(on.onOpen.mock.calls, "only one is the first").toEqual([[true], [false]]);
});

test("waits longer after each failure, up to a minute", async () => {
  vi.spyOn(Math, "random").mockReturnValue(1);
  fetchMock.mockRejectedValue(new TypeError("offline"));
  start();
  await tick();
  for (const seconds of [1, 2, 4, 8, 16, 32, 60, 60]) {
    const before = fetchMock.mock.calls.length;
    await tick(seconds * 1000 - 1);
    expect(fetchMock).toHaveBeenCalledTimes(before);
    await tick(1);
    expect(fetchMock).toHaveBeenCalledTimes(before + 1);
  }
});

test("a refused token is renewed once; still refused, it says so", async () => {
  fetchMock.mockImplementation(async () => refusal(401, "unauthorized"));
  start();
  await tick();
  expect(auth.refreshAccessToken).toHaveBeenCalledTimes(1);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(on.onRefused).toHaveBeenCalledWith(401, "unauthorized");
});

test("over the limit it waits at least a minute", async () => {
  fetchMock.mockImplementation(async () => refusal(429, "too_many_streams"));
  start();
  await tick(59_000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  await tick(61_000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

test("a silent stream is given up", async () => {
  const s = stream();
  fetchMock.mockImplementation(async (_url, init) => {
    init.signal?.addEventListener("abort", () => s.end());
    return s.response;
  });
  start();
  s.send(READY);
  await tick(50_000);
  s.send(": still here\n\n");
  await tick(50_000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  fetchMock.mockResolvedValue(stream().response);
  await tick(12_000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

test("a hidden tab lets go of its stream, and takes it up again when shown", async () => {
  setVisibility("hidden");
  start();
  await tick();
  expect(fetchMock).not.toHaveBeenCalled();

  fetchMock.mockImplementation(async () => stream().response);
  setVisibility("visible");
  await tick();
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const signal = fetchMock.mock.calls[0]?.[1].signal;
  setVisibility("hidden");
  await tick(10_000);
  expect(signal?.aborted, "a glance elsewhere").toBe(false);
  await tick(6_000);
  expect(signal?.aborted).toBe(true);
  setVisibility("visible");
  await tick();
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

test("stopping ends it for good", async () => {
  fetchMock.mockImplementation(async () => stream().response);
  start();
  await tick();
  stop?.();
  expect(fetchMock.mock.calls[0]?.[1].signal?.aborted).toBe(true);
  window.dispatchEvent(new Event("online"));
  await tick(120_000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
});
