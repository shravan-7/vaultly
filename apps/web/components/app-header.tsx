"use client";

import { useAuthStore } from "@/lib/auth-store";
import { useLogout } from "@/hooks/use-auth";
import { Button } from "@/components/ui/button";

export function AppHeader() {
  const user = useAuthStore((state) => state.user);
  const { logout } = useLogout();

  const handleLogout = async () => {
    await logout();
  };

  return (
    <header className="border-border bg-card border-b">
      <div className="flex h-16 items-center justify-between px-6">
        <div className="flex items-center gap-4">
          <h1 className="text-xl font-semibold">Vaultly</h1>
        </div>

        <div className="flex items-center gap-4">
          <div className="text-sm">
            <span className="text-muted-foreground">Signed in as </span>
            <span className="font-medium">{user?.email}</span>
          </div>
          <Button variant="outline" size="sm" onClick={handleLogout}>
            Sign out
          </Button>
        </div>
      </div>
    </header>
  );
}
