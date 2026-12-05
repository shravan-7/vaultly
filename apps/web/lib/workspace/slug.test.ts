import { describe, expect, it } from "vitest";
import { slugify } from "./slug";

// Same cases as the API's TestSlugify, so the preview never disagrees with
// the address the server derives.
describe("slugify", () => {
  it.each([
    ["Acme Corp", "acme-corp"],
    ["  Acme   Corp  ", "acme-corp"],
    ["Acme_Corp!! (EU)", "acme-corp-eu"],
    ["Ünïcode Café", "n-code-caf"],
    ["日本", "workspace"],
    ["!!", "workspace"],
    ["a", "workspace"],
    ["Team 42", "team-42"],
    ["ab ".repeat(40), "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-a"],
  ])("%j → %j", (name, slug) => {
    expect(slugify(name)).toBe(slug);
  });
});
