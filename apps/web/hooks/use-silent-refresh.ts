import { useEffect, useRef } from "react";
import { useAuthStore } from "@/app/store/auth";
import { authService } from "@/app/services/auth";

export function useSilentRefresh() {
  const { user, setAccessToken, isAuthenticated, clearAuth } = useAuthStore();
  const hasAttemptedRefresh = useRef(false);

  useEffect(() => {
    const shouldRefresh =
      isAuthenticated &&
      user &&
      !useAuthStore.getState().accessToken &&
      !hasAttemptedRefresh.current;

    if (shouldRefresh) {
      hasAttemptedRefresh.current = true;
      let mounted = true;

      authService
        .refreshToken()
        .then((newAccessToken) => {
          if (mounted) {
            setAccessToken(newAccessToken);
          }
        })
        .catch(() => {
          if (mounted) {
            clearAuth();
          }
        })
        .finally(() => {
          if (mounted) {
            hasAttemptedRefresh.current = false;
          }
        });

      return () => {
        mounted = false;
      };
    }
  }, [isAuthenticated, user, setAccessToken, clearAuth]);
}
