import { expect, it } from "vitest";
import { addressesIn } from "./invite-members";

it("finds the addresses in what's typed or pasted, each once", () => {
  expect(addressesIn("")).toEqual([]);
  expect(
    addressesIn(" ada@example.com, Jonas@Example.com;ada@example.com\n\nmo@example.com "),
  ).toEqual(["ada@example.com", "jonas@example.com", "mo@example.com"]);
});
