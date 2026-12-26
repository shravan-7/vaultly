import {
  HeadContent,
  Outlet,
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
  type RouteComponent,
} from "@tanstack/react-router";
import { ClientRoot } from "@/components/providers/client-root";
import { lazy } from "./lazy";
import AppError from "./pages/error-in-app";
import PublicError from "./pages/error";
import AppLoading from "./pages/loading";
import NotFound from "./pages/not-found";
import { requireSession, skipIfSignedIn } from "./session";

/**
 * Every page of the web app, and who may open it. A page's code is loaded when
 * it's first needed, or when a link to it is pointed at.
 */

const root = createRootRoute({
  component: () => (
    <ClientRoot>
      <HeadContent />
      <Outlet />
    </ClientRoot>
  ),
  head: () => ({ meta: [{ title: "Vaultly" }] }),
  errorComponent: PublicError,
  notFoundComponent: NotFound,
});

const titled = (title: string) => () => ({ meta: [{ title: `${title} | Vaultly` }] });

/** What follows a token's address must not learn it (docs/SECURITY.md). */
const noReferrer = { name: "referrer", content: "no-referrer" };
const titledAndUnreferred = (title: string) => () => ({
  meta: [{ title: `${title} | Vaultly` }, noReferrer],
});

const home = createRoute({
  getParentRoute: () => root,
  path: "/",
  beforeLoad: () => {
    throw redirect({ to: "/dashboard" });
  },
});

// -- Signing in ---------------------------------------------------------------

const auth = createRoute({
  getParentRoute: () => root,
  id: "auth",
  component: lazy(() => import("./layouts/auth-layout"), "AuthLayout"),
});

/** Whoever is signed in goes on instead. */
const signedOut = createRoute({
  getParentRoute: () => auth,
  id: "signed-out",
  beforeLoad: ({ location, preload }) => (preload ? undefined : skipIfSignedIn(location.searchStr)),
});

const signIn = createRoute({
  getParentRoute: () => signedOut,
  path: "/signin",
  head: titled("Sign in"),
  component: lazy(() => import("./pages/signin")),
});

const signUp = createRoute({
  getParentRoute: () => signedOut,
  path: "/signup",
  head: titled("Sign up"),
  component: lazy(() => import("./pages/signup")),
});

const forgotPassword = createRoute({
  getParentRoute: () => auth,
  path: "/forgot-password",
  head: titled("Forgot password"),
  component: lazy(() => import("./pages/forgot-password")),
});

const resetPassword = createRoute({
  getParentRoute: () => auth,
  path: "/reset-password",
  head: titledAndUnreferred("Choose a new password"),
  component: lazy(() => import("./pages/reset-password")),
});

const providerSignIn = createRoute({
  getParentRoute: () => auth,
  path: "/oauth/$provider",
  head: titled("Signing in"),
  component: lazy(() => import("./pages/provider-signin")),
});

// -- Where an emailed or shared link leads ------------------------------------

const publicPages = createRoute({
  getParentRoute: () => root,
  id: "public",
  component: lazy(() => import("./layouts/public-layout"), "PublicLayout"),
});

function publicPage<const TPath extends string>(
  path: TPath,
  title: string,
  component: RouteComponent,
) {
  return createRoute({
    getParentRoute: () => publicPages,
    path,
    head: titledAndUnreferred(title),
    component,
  });
}

const publicRoutes = publicPages.addChildren([
  publicPage(
    "/share",
    "Shared secret",
    lazy(() => import("@/components/shares/share-from-fragment"), "ShareFromFragment"),
  ),
  publicPage(
    "/share/$token",
    "Shared secret",
    lazy(() => import("./pages/share"), "OldSharePage"),
  ),
  publicPage(
    "/send",
    "Send a secret",
    lazy(() => import("@/components/shares/send-from-fragment"), "SendFromFragment"),
  ),
  publicPage(
    "/invite",
    "Workspace invitation",
    lazy(() => import("@/components/workspaces/invite-view"), "InviteView"),
  ),
  publicPage(
    "/verify-email",
    "Verify your email",
    lazy(() => import("@/components/account/verify-email-view"), "VerifyEmailView"),
  ),
  publicPage(
    "/confirm-email",
    "Confirm your new email",
    lazy(() => import("@/components/account/confirm-email-view"), "ConfirmEmailView"),
  ),
]);

// -- The app: a session is needed ---------------------------------------------

const app = createRoute({
  getParentRoute: () => root,
  id: "app",
  component: lazy(() => import("./layouts/app-layout"), "AppLayout"),
  // Not when a link is only pointed at. And not location.href: what follows a
  // # stays out of ?next=.
  beforeLoad: ({ location, preload }) =>
    preload ? undefined : requireSession(`${location.pathname}${location.searchStr}`),
  errorComponent: AppError,
});

function appPage<const TPath extends string>(
  path: TPath,
  title: string,
  component: RouteComponent,
) {
  return createRoute({ getParentRoute: () => app, path, head: titled(title), component });
}

const settings = createRoute({
  getParentRoute: () => app,
  path: "/settings",
  component: lazy(() => import("./layouts/settings-layout"), "SettingsLayout"),
});

function settingsPage<const TPath extends string>(
  path: TPath,
  title: string,
  component: RouteComponent,
) {
  return createRoute({ getParentRoute: () => settings, path, head: titled(title), component });
}

const settingsRoutes = settings.addChildren([
  createRoute({
    getParentRoute: () => settings,
    path: "/",
    beforeLoad: () => {
      throw redirect({ to: "/settings/profile", replace: true });
    },
  }),
  settingsPage(
    "/profile",
    "Profile",
    lazy(() => import("@/components/account/profile-settings"), "ProfileSettings"),
  ),
  settingsPage(
    "/security",
    "Security",
    lazy(() => import("./pages/security-settings")),
  ),
  settingsPage(
    "/notifications",
    "Notifications",
    lazy(() => import("@/components/account/notification-settings"), "NotificationSettings"),
  ),
  settingsPage(
    "/workspace",
    "Workspace",
    lazy(() => import("@/components/workspaces/workspace-settings"), "WorkspaceSettings"),
  ),
  settingsPage(
    "/members",
    "Members",
    lazy(() => import("@/components/workspaces/members-view"), "MembersView"),
  ),
  settingsPage(
    "/groups",
    "Groups",
    lazy(() => import("@/components/groups/groups-view"), "GroupsView"),
  ),
  settingsPage(
    "/groups/$id",
    "Group",
    lazy(() => import("./pages/group"), "GroupPage"),
  ),
  settingsPage(
    "/service-accounts",
    "Service accounts",
    lazy(
      () => import("@/components/service-accounts/service-accounts-view"),
      "ServiceAccountsView",
    ),
  ),
  settingsPage(
    "/service-accounts/$id",
    "Service account",
    lazy(() => import("./pages/service-account"), "ServiceAccountPage"),
  ),
  settingsPage(
    "/webhooks",
    "Webhooks",
    lazy(() => import("@/components/webhooks/webhooks-view"), "WebhooksView"),
  ),
  settingsPage(
    "/webhooks/$id",
    "Webhook",
    lazy(() => import("./pages/webhook"), "WebhookPage"),
  ),
]);

const admin = createRoute({
  getParentRoute: () => app,
  path: "/admin",
  component: lazy(() => import("./layouts/admin-layout"), "AdminLayout"),
});

function adminPage<const TPath extends string>(
  path: TPath,
  title: string,
  component: RouteComponent,
) {
  return createRoute({ getParentRoute: () => admin, path, head: titled(title), component });
}

const adminRoutes = admin.addChildren([
  adminPage(
    "/",
    "Users · Instance admin",
    lazy(() => import("@/components/admin/admin-users"), "AdminUsers"),
  ),
  adminPage(
    "/instance",
    "Instance · Instance admin",
    lazy(() => import("@/components/admin/instance-overview"), "InstanceOverview"),
  ),
  adminPage(
    "/audit",
    "Audit log · Instance admin",
    lazy(() => import("@/components/admin/instance-audit-log"), "InstanceAuditLog"),
  ),
]);

const appPages = [
  appPage(
    "/dashboard",
    "Home",
    lazy(() => import("@/components/dashboard/dashboard-view"), "DashboardView"),
  ),
  appPage(
    "/vaults",
    "Vaults",
    lazy(() => import("@/components/vaults/vaults-view"), "VaultsView"),
  ),
  appPage(
    "/vaults/expiring",
    "Expiring secrets",
    lazy(() => import("@/components/secrets/expiring-view"), "ExpiringView"),
  ),
  appPage(
    "/vaults/$id",
    "Vault",
    lazy(() => import("./pages/vault"), "VaultPage"),
  ),
  appPage(
    "/vaults/$id/import",
    "Import secrets",
    lazy(() => import("./pages/import-secrets"), "ImportPage"),
  ),
  appPage(
    "/vaults/$id/exports/$exportId",
    "Export",
    lazy(() => import("./pages/export"), "ExportPage"),
  ),
  appPage(
    "/vaults/$id/secrets/new",
    "New secret",
    lazy(() => import("./pages/secret-editor"), "NewSecretPage"),
  ),
  appPage(
    "/vaults/$id/secrets/$sid",
    "Secret",
    lazy(() => import("./pages/secret"), "SecretPage"),
  ),
  appPage(
    "/vaults/$id/secrets/$sid/edit",
    "Edit secret",
    lazy(() => import("./pages/secret-editor"), "EditSecretPage"),
  ),
  appPage(
    "/secrets",
    "All secrets",
    lazy(() => import("@/components/secrets/secrets-view"), "SecretsView"),
  ),
  appPage(
    "/secrets/new",
    "New secret",
    lazy(() => import("@/components/secrets/secret-editor"), "NewSecretAnywhere"),
  ),
  appPage(
    "/secret-health",
    "Health",
    lazy(() => import("@/components/secrets/health-view"), "HealthView"),
  ),
  appPage(
    "/share-links",
    "Share links",
    lazy(() => import("@/components/shares/share-links-view"), "ShareLinksView"),
  ),
  appPage(
    "/trash",
    "Trash",
    lazy(() => import("@/components/trash/trash-view"), "TrashView"),
  ),
  appPage(
    "/access",
    "Access",
    lazy(() => import("@/components/access/access-view"), "AccessView"),
  ),
  appPage(
    "/access-requests",
    "Access requests",
    lazy(() => import("@/components/access/access-requests-view"), "AccessRequestsView"),
  ),
  appPage(
    "/audit-log",
    "Audit log",
    lazy(() => import("@/components/audit/audit-log-view"), "AuditLogView"),
  ),
  appPage(
    "/audit-log/known",
    "What someone knows",
    lazy(() => import("@/components/audit/known-secrets-view"), "KnownSecretsView"),
  ),
  appPage(
    "/workspaces",
    "Workspaces",
    lazy(() => import("@/components/workspaces/workspaces-view"), "WorkspacesView"),
  ),
  appPage(
    "/device",
    "Sign in the CLI",
    lazy(() => import("@/components/account/device-approval"), "DeviceApproval"),
  ),
] as const;

/** Addresses keep plain text: the default writes "123" and true as JSON. */
const parseSearch = (search: string): Record<string, string | string[]> => {
  const params = new URLSearchParams(search);
  return Object.fromEntries(
    [...new Set(params.keys())].map((key) => {
      const all = params.getAll(key);
      return [key, all.length > 1 ? all : (all[0] ?? "")];
    }),
  );
};

const stringifySearch = (search: Record<string, unknown>): string => {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(search)) {
    if (value == null) continue;
    for (const one of Array.isArray(value) ? value : [value]) params.append(key, String(one));
  }
  const text = params.toString();
  return text ? `?${text}` : "";
};

export const router = createRouter({
  routeTree: root.addChildren([
    home,
    auth.addChildren([
      signedOut.addChildren([signIn, signUp]),
      forgotPassword,
      resetPassword,
      providerSignIn,
    ]),
    publicRoutes,
    app.addChildren([...appPages, settingsRoutes, adminRoutes]),
  ]),
  parseSearch,
  stringifySearch,
  scrollRestoration: true,
  // An address that leads nowhere is outside the shell, whoever is signed in.
  notFoundMode: "root",
  defaultPendingComponent: AppLoading,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
