import { Link } from "@/components/link";
import { buttonStyles } from "@/components/app/styles";
import { useDocumentTitle } from "@/hooks/use-document-title";

/**
 * Not Found - a URL that leads nowhere
 *
 * What happened, and the one way onward: "/", which leads to the dashboard
 * or to sign-in.
 */
export default function NotFound() {
  useDocumentTitle("Not found");
  return (
    <main
      id="main"
      className="bg-background text-foreground flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <div className="w-full max-w-md text-center">
        <p className="text-muted-foreground text-sm font-medium">Not found</p>
        <h1 className="mt-6 text-3xl font-semibold tracking-[-0.02em] text-balance">
          Nothing is kept at this address.
        </h1>
        <p className="text-muted-foreground mx-auto mt-4 max-w-[44ch] text-base leading-relaxed">
          The page may have been moved, or it never existed.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <Link href="/" className={buttonStyles.primary}>
            Go to Vaultly
          </Link>
        </div>
      </div>
    </main>
  );
}
