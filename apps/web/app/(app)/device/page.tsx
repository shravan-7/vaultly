import type { Metadata } from "next";
import { DeviceApproval } from "@/components/account/device-approval";

/** Sign in the command-line client from the browser (Slice 8.2). */
export const metadata: Metadata = {
  title: "Sign in the CLI",
  robots: { index: false, follow: false },
};

export default function DevicePage() {
  // The code is always typed, never read from the URL (ADR-066).
  return <DeviceApproval />;
}
