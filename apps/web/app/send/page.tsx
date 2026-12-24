import type { Metadata } from "next";
import { SendFromFragment } from "@/components/shares/send-from-fragment";
import ShareLayout from "../share/layout";

export const metadata: Metadata = {
  title: "Send a secret",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

/** Opens /send#<token>: the browser never sends what follows the # (ADR-086). */
export default function SendPage() {
  return (
    <ShareLayout>
      <SendFromFragment />
    </ShareLayout>
  );
}
