import { useRouter } from "next/navigation";
import { useAuthStore } from "@/lib/auth-store";
import { authService } from "@/lib/auth-service";

export function useLogout() {
  const router = useRouter();
  const clearAuth = useAuthStore((state) => state.clearAuth);

  const logout = async () => {
    try {
      await authService.logout();
      clearAuth();
      router.push("/login");
    } catch (error) {
      console.error("Logout error:", error);
      throw error;
    }
  };

  return { logout };
}
