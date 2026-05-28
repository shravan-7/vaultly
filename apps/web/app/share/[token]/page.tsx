/**
 * Share Link Page - Public
 *
 * Renders password gate or secret viewer for secure share links.
 * This is a Server Component that fetches link metadata from the API.
 *
 * TODO: Implement share link viewer with:
 * - Fetch link metadata server-side
 * - Password gate if link is password-protected
 * - Secret display after authentication
 * - Audit log entry for each view (with IP capture)
 */
export default function ShareLinkPage({
  params,
}: {
  params: { token: string };
}) {
  return (
    <div className="bg-background flex min-h-screen items-center justify-center p-4">
      <div className="border-border bg-card w-full max-w-md rounded-lg border p-8">
        <h1 className="mb-4 text-2xl font-semibold">Secure Share</h1>
        <p className="text-muted-foreground">
          Share link viewer to be implemented. Token: {params.token}
        </p>
      </div>
    </div>
  );
}
