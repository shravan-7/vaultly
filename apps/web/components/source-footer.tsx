import { getSourceUrl } from "@/lib/site-server";
import { LICENSE_SPDX, LICENSE_URL } from "@/lib/site";

/**
 * SourceFooter - this instance's source and license, on every page that opens
 * without signing in (AGPL §13, ADR-056). Signed in, the user menu has it.
 */
export async function SourceFooter() {
  const sourceUrl = await getSourceUrl();
  const link = "hover:text-foreground underline-offset-4 hover:underline transition-colors";
  return (
    <footer className="text-muted-foreground flex items-center justify-center gap-5 px-4 py-6 text-[12px]">
      <a href={sourceUrl} className={link}>
        Source code
      </a>
      <a href={LICENSE_URL} className={link}>
        {LICENSE_SPDX}
      </a>
    </footer>
  );
}
