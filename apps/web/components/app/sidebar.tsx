import { Logo } from "@/components/logo";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";

/**
 * Sidebar - the app's fixed registry
 *
 * A quiet second surface (one step lighter than the working ground)
 * ruled off from the content: identity up top, the five destinations,
 * and the session pinned to the bottom edge.
 */
export function Sidebar() {
  return (
    <aside className="bg-env-ink-2 border-env-line sticky top-0 hidden h-dvh w-64 shrink-0 flex-col border-r lg:flex">
      <div className="border-env-line-soft flex h-16 items-center gap-2.5 border-b px-5">
        <Logo size={26} showText={false} priority />
        <span className="text-env-cream text-[17px] font-semibold tracking-[-0.01em]">Vaultly</span>
      </div>
      <div className="flex-1 overflow-y-auto p-3">
        <SidebarNav />
      </div>
      <div className="border-env-line-soft border-t p-3">
        <UserMenu />
      </div>
    </aside>
  );
}
