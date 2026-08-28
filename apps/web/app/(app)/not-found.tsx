import Link from "next/link";
import { FileQuestion } from "lucide-react";
import { PageHeader } from "@/components/app";

/**
 * App Not Found - an unregistered address, inside the shell
 *
 * Reached when a real page calls notFound() (a vault that was revoked,
 * a request that expired) or a link lands nowhere. The way back is the
 * dashboard; nothing else pretends to know more.
 */
export default function AppNotFound() {
  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader
        title="Not found"
        description="Nothing is registered at this address. It may have been revoked, expired, or never existed."
      />

      <div className="bg-env-ink-2 border-env-line mt-8 rounded-sm border p-6 sm:p-8">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className="border-env-line bg-env-cream-faint text-env-cream-mid flex size-10 shrink-0 items-center justify-center rounded-sm border"
          >
            <FileQuestion size={18} strokeWidth={1.75} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-env-cream-mid text-[13px] leading-relaxed">
              If you followed a share link or a vault reference here, ask the sender to re-issue it.
            </p>
            <Link
              href="/dashboard"
              className="text-env-cream border-env-cream-dim hover:bg-env-cream-faint mt-5 inline-flex h-10 items-center rounded-sm border px-4 text-[13px] font-medium transition-colors"
            >
              Back to dashboard
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
