import { expect, it } from "vitest";
import { SECRET_BULK_MAX } from "@/types";
import { byVault } from "./by-vault";

it("groups secrets by vault, no more in each than one request takes", () => {
  expect(byVault([])).toEqual([]);
  expect(
    byVault([
      { id: "1", vaultId: "a" },
      { id: "2", vaultId: "b" },
      { id: "3", vaultId: "a" },
    ]),
  ).toEqual([
    ["a", ["1", "3"]],
    ["b", ["2"]],
  ]);
  const many = Array.from({ length: SECRET_BULK_MAX + 1 }, (_, i) => ({
    id: `${i}`,
    vaultId: "a",
  }));
  expect(byVault(many).map(([, ids]) => ids.length)).toEqual([SECRET_BULK_MAX, 1]);
});
