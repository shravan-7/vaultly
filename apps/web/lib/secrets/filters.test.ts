import { describe, expect, it } from "vitest";
import {
  NO_FILTERS,
  hasFilters,
  parseFilters,
  parseListState,
  serializeFilters,
  serializeListState,
  toggle,
} from "./filters";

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

  it("keeps the vault, favorites and sort of the list across vaults", () => {
    const query = "q=db&vault=6f1c2d3e-0000-4000-8000-000000000001&favorites=1&sort=name";
    const state = parseListState(new URLSearchParams(query));
    expect(state).toMatchObject({ favorites: true, sort: "name" });
    expect(serializeListState(state).toString()).toBe(query);
    expect(parseListState(new URLSearchParams("vault=nope&sort=nope"))).toEqual({
      filters: NO_FILTERS,
      sort: "",
      vaultId: "",
      favorites: false,
    });
  });

  it("toggles a value in and out", () => {
    expect(toggle(["a"], "b")).toEqual(["a", "b"]);
    expect(toggle(["a", "b"], "a")).toEqual(["b"]);
  });
});
