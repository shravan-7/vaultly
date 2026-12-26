import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { RouterProvider } from "@tanstack/react-router";
import { router } from "./router";
import { rememberSignIns } from "./session";
import { registerAuthInterceptors } from "@/lib/auth";
import { loadSourceUrl } from "@/lib/source-url";
import { registerWorkspaceInterceptor } from "@/lib/workspace/resolve";
import { apiClient } from "@/services/api-client";

// Before anything asks the API: a request without its token is refused.
registerAuthInterceptors(apiClient);
registerWorkspaceInterceptor(apiClient);
rememberSignIns();
void loadSourceUrl();

const root = document.getElementById("root");
if (!root) throw new Error("index.html has no #root");

// The page's code, while the API is asked about the session: one after the
// other, a slow connection waits twice.
for (const { routeId } of router.matchRoutes(router.latestLocation)) {
  const component = router.routesById[routeId as keyof typeof router.routesById]?.options.component;
  if (component && "preload" in component) void component.preload?.();
}

// index.html's logo stays until there's a page to show.
void router.load().finally(() =>
  createRoot(root).render(
    <StrictMode>
      <RouterProvider router={router} />
    </StrictMode>,
  ),
);
