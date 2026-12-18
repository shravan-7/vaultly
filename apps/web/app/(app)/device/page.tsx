import type { Metadata } from "next";
import { Suspense } from "react";
import { DeviceApproval } from "@/components/account/device-approval";

/** Sign in the command-line client from the browser (Slice 8.2). */
export const metadata: Metadata = {
  title: "Sign in the CLI",
  robots: { index: false, follow: false },
};

export default function DevicePage() {
  // DeviceApproval reads ?code=, which needs a Suspense boundary for the
  // static prerender.
  return (
    <Suspense>
      <DeviceApproval />
    </Suspense>
  );
}
