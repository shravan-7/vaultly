import { expect, test, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";

const vaults = vi.hoisted(() => ({ data: undefined as unknown }));
vi.mock("@/lib/vaults/hooks", () => ({ useAllVaults: () => vaults }));

import { VaultSelect } from "./vault-select";

const vault = (id: string, access = "full") => ({ id, name: id, access });

function Form() {
  const { register, setValue } = useForm({ defaultValues: { vaultId: "" } });
  return (
    <VaultSelect
      id="v"
      registration={register("vaultId")}
      choose={(id) => setValue("vaultId", id)}
    />
  );
}

test("the only vault someone can open is chosen, once the vaults are there", () => {
  vaults.data = undefined;
  const { rerender } = render(<Form />);
  expect(screen.getByLabelText("Vault")).toHaveValue("");
  vaults.data = [vault("Production"), vault("Payroll", "none")];
  rerender(<Form />);
  expect(screen.getByLabelText("Vault")).toHaveValue("Production");
});

test("with more than one, they choose", () => {
  vaults.data = [vault("Production"), vault("Staging")];
  render(<Form />);
  expect(screen.getByLabelText("Vault")).toHaveValue("");
});
