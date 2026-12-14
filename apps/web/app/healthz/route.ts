/**
 * Liveness for the container health check (Slice 6.3): answers when the
 * server is up, with no dependency on the API.
 */
export const dynamic = "force-dynamic";

export function GET(): Response {
  return new Response("ok", { headers: { "Cache-Control": "no-store" } });
}
