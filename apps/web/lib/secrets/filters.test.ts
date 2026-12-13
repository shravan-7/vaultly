import { describe, expect, it } from "vitest";
import { NO_FILTERS, hasFilters, parseFilters, serializeFilters, toggle } from "./filters";

describe("secret filters in the URL", () => {
  it("round-trips every filter", () => {
    const f = {
      q: "stripe",
      types: ["api_key", "password"] as const,
      environments: ["production", "staging"] as const,
      statuses: ["active", "expiring"] as const,
      tags: ["billing", "core"],
      tagMatch: "any" as const,
    };
    const params = serializeFilters({
      ...f,
      types: [...f.types],
      environments: [...f.environments],
      statuses: [...f.statuses],
    });
    expect(params.toString()).toBe(
      "q=stripe&type=api_key&type=password&environment=production&environment=staging&status=active&status=expiring&tags=billing%2Ccore&tagMatch=any",
    );
    expect(parseFilters(params)).toEqual({
      ...f,
      types: [...f.types],
      environments: [...f.environments],
      statuses: [...f.statuses],
    });
  });

  it("leaves no trace when nothing is filtered", () => {
    expect(serializeFilters(NO_FILTERS).toString()).toBe("");
    expect(hasFilters(parseFilters(new URLSearchParams()))).toBe(false);
  });

  it("accepts comma-separated and repeated values, and drops unknown ones", () => {
    const f = parseFilters(
      new URLSearchParams("type=ssh_key,nope&type=password&environment=prod&status=expired,bogus"),
    );
    expect(f.types).toEqual(["ssh_key", "password"]);
    expect(f.environments).toEqual([]);
    expect(f.statuses).toEqual(["expired"]);
  });

  it("only says 'any' when there is more than one tag to choose between", () => {
    const one = serializeFilters({ ...NO_FILTERS, tags: ["a"], tagMatch: "any" });
    expect(one.has("tagMatch")).toBe(false);
  });

  it("toggles a value in and out", () => {
    expect(toggle(["a"], "b")).toEqual(["a", "b"]);
    expect(toggle(["a", "b"], "a")).toEqual(["b"]);
  });
});
