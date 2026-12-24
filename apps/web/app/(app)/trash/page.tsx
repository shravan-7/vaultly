import type { Metadata } from "next";
import { TrashView } from "@/components/trash/trash-view";

export const metadata: Metadata = {
  title: "Trash",
  description: "Deleted secrets and vaults that can still be restored.",
};

export default function TrashPage() {
  return <TrashView />;
}
