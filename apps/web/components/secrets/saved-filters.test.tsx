import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { NO_FILTERS } from "@/lib/secrets/filters";
import type { SavedFilter } from "@/services/saved-filters";

const saved: SavedFilter[] = [
  {
    id: "f1",
    vaultId: "v1",
    name: "Prod billing",
    filters: { ...NO_FILTERS, environments: ["production"], tags: ["billing"] },
    createdAt: "2026-12-13T00:00:00Z",
    updatedAt: "2026-12-13T00:00:00Z",
  },
];
vi.mock("@/lib/saved-filters/hooks", () => ({
  useSavedFilters: () => ({ data: saved }),
  useRenameSavedFilter: () => ({ mutateAsync: vi.fn() }),
  useDeleteSavedFilter: () => ({ mutateAsync: vi.fn() }),
  useSaveFilter: () => ({ mutateAsync: vi.fn() }),
}));

import { SavedFiltersMenu } from "./saved-filters";

describe("SavedFiltersMenu", () => {
  it("applies a saved filter and closes", () => {
    const onApply = vi.fn();
    render(<SavedFiltersMenu vaultId="v1" onApply={onApply} />);
    fireEvent.click(screen.getByRole("button", { name: /^Saved/ }));
    fireEvent.click(screen.getByRole("button", { name: "Prod billing" }));
    expect(onApply).toHaveBeenCalledWith({
      ...NO_FILTERS,
      environments: ["production"],
      tags: ["billing"],
    });
    expect(screen.queryByRole("list", { name: "Saved filters" })).not.toBeInTheDocument();
  });
});
