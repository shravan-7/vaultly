import { redirect } from "next/navigation";

/**
 * App Root Page
 *
 * Per PRD §18.2, /app is the Dashboard route.
 * This redirects to /app/dashboard for a cleaner URL structure.
 */
export default function AppPage() {
  redirect("/app/dashboard");
}
