import axios, { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from "axios";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  __resetReverify,
  onReverifyError,
  reverifyWith,
  setReverifyPrompter,
  withReverification,
} from "./reverify";
import { pendingSessionSwap, swapSession } from "./swap";

const required = {
  error: { code: "reverification_required", message: "Confirm it's you to continue." },
};

/** A client whose /action answers 403 until /auth/reverify succeeded. */
function makeClient(opts: { reverifyAnswer?: (body: unknown) => [number, unknown] } = {}) {
  let verified = false;
  const calls: string[] = [];
  const adapter: AxiosAdapter = async (config: InternalAxiosRequestConfig) => {
    calls.push(config.url ?? "");
    const respond = (status: number, data: unknown) => {
      const response = { status, data, statusText: "", headers: {}, config };
      if (status >= 400) {
        throw new AxiosError("fail", String(status), config, null, response);
      }
      return response;
    };
    if (config.url === "/auth/reverify") {
      const [status, data] = opts.reverifyAnswer?.(JSON.parse(config.data as string)) ?? [200, {}];
      if (status === 200) verified = true;
      return respond(status, data);
    }
    return verified ? respond(200, { data: "done" }) : respond(403, required);
  };
  const client = axios.create({ adapter });
  client.interceptors.response.use(undefined, (error: AxiosError) =>
    onReverifyError(client, error),
  );
  return {
    client,
    calls,
    verify: () => {
      verified = true;
    },
  };
}

afterEach(() => __resetReverify());

describe("onReverifyError", () => {
  it("asks once, then retries the action", async () => {
    const { client, calls, verify } = makeClient();
    const prompt = vi.fn(async () => verify());
    setReverifyPrompter(prompt);
    const res = await client.post("/action");
    expect(res.data).toEqual({ data: "done" });
    expect(prompt).toHaveBeenCalledTimes(1);
    expect(calls).toEqual(["/action", "/action"]);
  });

  it("shares one prompt between requests that need it together", async () => {
    const { client, verify } = makeClient();
    let release = () => {};
    const prompt = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          release = () => {
            verify();
            resolve();
          };
        }),
    );
    setReverifyPrompter(prompt);
    const both = Promise.all([client.get("/action"), client.get("/action")]);
    await vi.waitFor(() => expect(prompt).toHaveBeenCalledTimes(1));
    release();
    await both;
    expect(prompt).toHaveBeenCalledTimes(1);
  });

  it("fails with the original error when cancelled", async () => {
    const { client } = makeClient();
    setReverifyPrompter(() => Promise.reject(new Error("Cancelled")));
    await expect(client.post("/action")).rejects.toMatchObject({ response: { status: 403 } });
  });

  it("uses a password the form already has, without asking", async () => {
    const { client, calls } = makeClient();
    const prompt = vi.fn(async () => {});
    setReverifyPrompter(prompt);
    await client.post("/action", {}, reverifyWith("pw"));
    expect(prompt).not.toHaveBeenCalled();
    expect(calls).toEqual(["/action", "/auth/reverify", "/action"]);
  });

  it("asks for a code when the account has two-factor on", async () => {
    const { client, verify } = makeClient({
      reverifyAnswer: () => [400, { error: { code: "validation_error", field: "code" } }],
    });
    const prompt = vi.fn(async () => verify());
    setReverifyPrompter(prompt);
    await client.post("/action", {}, reverifyWith("pw"));
    expect(prompt).toHaveBeenCalledTimes(1);
  });

  it("leaves a wrong password to the form", async () => {
    const { client } = makeClient({
      reverifyAnswer: () => [400, { error: { code: "validation_error", field: "password" } }],
    });
    const prompt = vi.fn(async () => {});
    setReverifyPrompter(prompt);
    await expect(client.post("/action", {}, reverifyWith("nope"))).rejects.toMatchObject({
      response: { data: { error: { field: "password" } } },
    });
    expect(prompt).not.toHaveBeenCalled();
  });

  it("reads the error from a blob download", async () => {
    const adapter: AxiosAdapter = async (config) => {
      throw new AxiosError("fail", "403", config, null, {
        status: 403,
        data: new Blob([JSON.stringify(required)]),
        statusText: "",
        headers: {},
        config,
      });
    };
    const client = axios.create({ adapter });
    client.interceptors.response.use(undefined, (error: AxiosError) =>
      onReverifyError(client, error),
    );
    const prompt = vi.fn(() => Promise.reject(new Error("Cancelled")));
    setReverifyPrompter(prompt);
    await expect(client.get("/export", { responseType: "blob" })).rejects.toMatchObject({
      response: { data: required },
    });
    expect(prompt).toHaveBeenCalledTimes(1);
  });

  it("a new dialog asks again after the old one went away mid-prompt", async () => {
    const { client, verify } = makeClient();
    setReverifyPrompter(() => new Promise<void>(() => {})); // never answered
    void client.get("/action").catch(() => {});
    await new Promise((resolve) => setTimeout(resolve, 0));
    const prompt = vi.fn(async () => verify());
    setReverifyPrompter(prompt);
    await client.get("/action");
    expect(prompt).toHaveBeenCalledTimes(1);
  });

  it("leaves other 403s alone", async () => {
    const adapter: AxiosAdapter = async (config) => {
      throw new AxiosError("fail", "403", config, null, {
        status: 403,
        data: { error: { code: "forbidden" } },
        statusText: "",
        headers: {},
        config,
      });
    };
    const client = axios.create({ adapter });
    client.interceptors.response.use(undefined, (error: AxiosError) =>
      onReverifyError(client, error),
    );
    const prompt = vi.fn(async () => {});
    setReverifyPrompter(prompt);
    await expect(client.get("/x")).rejects.toBeInstanceOf(AxiosError);
    expect(prompt).not.toHaveBeenCalled();
  });
});

describe("withReverification", () => {
  it("asks between two swaps, never during one", async () => {
    const { client, calls, verify } = makeClient();
    // A 401 during a swap waits for it, so a dialog inside one would hang.
    const prompt = vi.fn(async () => {
      expect(pendingSessionSwap()).toBeNull();
      verify();
    });
    setReverifyPrompter(prompt);
    const done = await withReverification((noPrompt) =>
      swapSession(async (config) => {
        await client.post("/action", {}, { ...config, ...noPrompt });
        return {};
      }),
    );
    expect(done).toEqual({});
    expect(prompt).toHaveBeenCalledTimes(1);
    expect(calls).toEqual(["/action", "/action"]);
  });

  it("fails with the action's own error when cancelled, and passes others on", async () => {
    const { client } = makeClient();
    setReverifyPrompter(async () => {
      throw new Error("Cancelled");
    });
    await expect(
      withReverification((noPrompt) => client.post("/action", {}, noPrompt)),
    ).rejects.toMatchObject({ response: { status: 403 } });
    const other = new Error("other");
    await expect(withReverification(() => Promise.reject(other))).rejects.toBe(other);
  });
});
