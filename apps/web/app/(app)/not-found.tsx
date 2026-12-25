import Link from "next/link";
import { PageHeader, buttonStyles } from "@/components/app";

/**
 * App Not Found - an unregistered address, inside the shell
 *
 * Reached when a real page calls notFound() (a vault that was revoked,
 * a request that expired) or a link lands nowhere. The way back is the
 * dashboard; nothing else pretends to know more.
 */
export default function AppNotFound() {
  return (
    <div className="max-w-3xl">
      <PageHeader
        title="Not found"
        description="Nothing is at this address. It may have been revoked, expired, or never existed."
      />

      <p className="text-muted-foreground mt-7 text-base">
        If you followed a share link or a link to a vault here, ask the sender for a new one.
      </p>
      <Link href="/dashboard" className={`${buttonStyles.outline} mt-6`}>
        Back to dashboard
      </Link>
    </div>
  );
}
