import { AxiosError, AxiosHeaders } from "axios";
import { describe, expect, it } from "vitest";
import { getErrorMessage } from "./api-errors";

describe("getErrorMessage", () => {
  it("says the server took too long, and not to retry blindly", () => {
    const error = new AxiosError("timeout of 35000ms exceeded", "ECONNABORTED");
    expect(getErrorMessage(error)).toMatch(/took too long.*Check whether it worked/);
  });

  it("says the server can't be reached", () => {
    expect(getErrorMessage(new AxiosError("Network Error", "ERR_NETWORK"))).toMatch(
      /Couldn't reach the server/,
    );
  });

  it("gives the API's own message when there is one", () => {
    const config = { headers: new AxiosHeaders() };
    const error = new AxiosError("Request failed", "ERR_BAD_REQUEST", config, null, {
      status: 413,
      statusText: "",
      headers: {},
      config,
      data: { error: { code: "request_too_large", message: "The request is too large." } },
    });
    expect(getErrorMessage(error)).toBe("The request is too large.");
  });
});
