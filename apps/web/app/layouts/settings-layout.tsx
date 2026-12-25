import { Outlet } from "@tanstack/react-router";
import { SettingsNav, SettingsTitle } from "@/components/app/settings-nav";

/**
 * Settings Layout - section frame
 *
 * The open section's title, and the section list beside its content.
 */
export function SettingsLayout() {
  return (
    <div>
      <SettingsTitle />
      <div className="mt-9 grid gap-9 lg:grid-cols-[208px_minmax(0,1fr)] lg:gap-14">
        <SettingsNav />
        <div className="min-w-0">
          <Outlet />
        </div>
      </div>
    </div>
  );
}
