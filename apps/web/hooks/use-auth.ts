import { useRouter } from "next/navigation";
import { useAuthStore } from "@/app/store/auth";
import { authService } from "@/app/services/auth";

export function useLogout() {
  const router = useRouter();
  const clearAuth = useAuthStore((state) => state.clearAuth);

  const logout = async () => {
    try {
      await authService.logout();
      clearAuth();
      router.push("/signin");
    } catch (error) {
      console.error("Logout error:", error);
      throw error;
    }
  };

  return { logout };
}
