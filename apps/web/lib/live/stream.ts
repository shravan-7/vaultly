import { API_BASE_URL } from "@/lib/api-base-url";
import { ensureValidAccessToken, refreshAccessToken } from "@/lib/auth/refresh";

/**
 * The live update stream (Slice 10.5, API ADR-077): server-sent events, read
 * with fetch because EventSource can't send the Authorization header. It says
 * only which kinds of things changed; the pages load them again.
 *
 * Whatever goes wrong it tries again, later each time, and the pages' own
 * polling carries on meanwhile. It's closed while the tab is hidden: a
 * browser allows six connections to a site over HTTP/1.1, all tabs together.
 */

const MAX_BACKOFF_MS = 60_000;
/** The API sends something every 25 seconds; silence means it's gone. */
const SILENCE_MS = 60_000;
/** How long a hidden tab keeps its stream, for a glance at another tab. */
const HIDDEN_MS = 15_000;

export interface LiveStreamOptions {
  workspaceId: string;
  /** Changes before this may have been missed; `first` when none opened before it. */
  onOpen: (first: boolean) => void;
  onChange: (topics: string[]) => void;
  /** The API said no, with its error code, if it gave one. */
  onRefused: (status: number, code?: string) => void;
}

/** Keeps a stream open until the returned function is called. */
export function startLiveStream(options: LiveStreamOptions): () => void {
  let stopped = false;
  let failures = 0;
  let first = true;
  let running: AbortController | null = null;
  let hiddenTimer: ReturnType<typeof setTimeout> | undefined;

  const run = async (signal: AbortSignal) => {
    while (!signal.aborted) {
      const wait = await connect(signal);
      if (!signal.aborted) await sleep(wait, signal);
    }
  };

  /** One stream, from opening to its end; returns how long to wait before the next. */
  const connect = async (signal: AbortSignal): Promise<number> => {
    const connection = new AbortController();
    const abort = () => connection.abort();
    signal.addEventListener("abort", abort);
    let silence = setTimeout(abort, SILENCE_MS);
    try {
      const response = await request(connection.signal);
      if (signal.aborted) return 0;
      if (!response.ok || !response.body) {
        options.onRefused(response.status, await errorCode(response));
        failures += 1;
        // Too many streams, or an API without them: not soon, then.
        const settled = response.status === 429 || response.status === 404;
        return settled ? MAX_BACKOFF_MS * (1 + Math.random()) : backoff(failures);
      }
      for await (const event of readEvents(response.body)) {
        clearTimeout(silence);
        silence = setTimeout(abort, SILENCE_MS);
        if (signal.aborted) return 0;
        if (event.name === "ready") {
          failures = 0;
          options.onOpen(first);
          first = false;
        } else if (event.name === "change") {
          options.onChange(topicsOf(event.data));
        }
      }
      // The API ends streams now and then, and when access changes.
      return 250 + Math.random() * 750;
    } catch {
      failures += 1;
      return backoff(failures);
    } finally {
      clearTimeout(silence);
      signal.removeEventListener("abort", abort);
      connection.abort();
    }
  };

  const request = async (signal: AbortSignal): Promise<Response> => {
    const open = (token: string) =>
      fetch(`${API_BASE_URL}/events`, {
        headers: {
          Accept: "text/event-stream",
          Authorization: `Bearer ${token}`,
          "X-Workspace-ID": options.workspaceId,
        },
        cache: "no-store",
        signal,
      });
    const response = await open(await ensureValidAccessToken());
    if (response.status !== 401) return response;
    // Refused for the token: a new one, once.
    await response.body?.cancel();
    return open(await refreshAccessToken().catch(() => ""));
  };

  const open = () => {
    if (stopped || running) return;
    running = new AbortController();
    void run(running.signal);
  };
  const close = () => {
    running?.abort();
    running = null;
  };
  const onVisibility = () => {
    clearTimeout(hiddenTimer);
    if (document.visibilityState === "hidden") hiddenTimer = setTimeout(close, HIDDEN_MS);
    else open();
  };
  /** Back online: now, not when the wait is over. */
  const onOnline = () => {
    if (document.visibilityState === "hidden") return;
    close();
    open();
  };

  document.addEventListener("visibilitychange", onVisibility);
  window.addEventListener("online", onOnline);
  if (document.visibilityState !== "hidden") open();
  return () => {
    stopped = true;
    clearTimeout(hiddenTimer);
    document.removeEventListener("visibilitychange", onVisibility);
    window.removeEventListener("online", onOnline);
    close();
  };
}

/** 1 second, then twice as long each time, up to a minute; less up to half, so tabs spread out. */
function backoff(failures: number): number {
  return Math.min(MAX_BACKOFF_MS, 1000 * 2 ** (failures - 1)) * (0.5 + Math.random() / 2);
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    signal.addEventListener("abort", done);
  });
}

async function errorCode(response: Response): Promise<string | undefined> {
  try {
    const body = (await response.json()) as { error?: { code?: string } };
    return body.error?.code;
  } catch {
    return undefined;
  }
}

function topicsOf(data: string): string[] {
  try {
    const { topics } = JSON.parse(data) as { topics?: unknown };
    return Array.isArray(topics) ? topics.filter((t) => typeof t === "string") : [];
  } catch {
    return [];
  }
}

/**
 * The events in a stream. Only what the API writes: an `event:` and one
 * `data:` line, ended by an empty line. Comments, its heartbeat, come as
 * events without a name.
 */
export async function* readEvents(
  body: ReadableStream<Uint8Array>,
): AsyncGenerator<{ name: string; data: string }> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return;
      buffer += decoder.decode(value, { stream: true });
      const blocks = buffer.split("\n\n");
      buffer = blocks.pop() ?? "";
      for (const block of blocks) {
        const field = (name: string) =>
          block
            .split("\n")
            .find((line) => line.startsWith(`${name}: `))
            ?.slice(name.length + 2) ?? "";
        yield { name: field("event"), data: field("data") };
      }
    }
  } finally {
    await reader.cancel().catch(() => undefined);
  }
}
