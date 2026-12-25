import type { Metadata } from "next";
import { NewSecretAnywhere } from "@/components/secrets/secret-editor";

export const metadata: Metadata = { title: "New secret" };

export default function NewSecretPage() {
  return <NewSecretAnywhere />;
}
