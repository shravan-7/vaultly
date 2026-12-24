import { QueryCache, QueryClient } from "@tanstack/react-query";
import { toast } from "@/components/app/toast";
import { isRateLimited, rateLimitMessage, retryAfterSeconds } from "@/lib/rate-limit";

const RATE_LIMIT_TOAST_ID = "rate-limited";

/**
 * The app's shared query client. A module singleton so non-React code
 * (the workspace header interceptor) can read cached data synchronously.
 *
 * Retries are kept low and refetch-on-focus off: the API is a local
 * service, and a failed background fetch should fail quietly once.
 */
export const queryClient = new QueryClient({
  // A background load over the rate limit has no other place to say so: one
  // toast (a fixed id, so several failing queries share it) with the wait.
  // Mutations show the same message through getErrorMessage.
  queryCache: new QueryCache({
    onError: (error) => {
      if (isRateLimited(error)) {
        toast.error(rateLimitMessage(retryAfterSeconds(error)), undefined, RATE_LIMIT_TOAST_ID);
      }
    },
  }),
  defaultOptions: {
    // Without a connection a request fails at once and the page says why;
    // the default would leave it waiting, with nothing on screen.
    mutations: { networkMode: "always" },
    queries: {
      networkMode: "always",
      refetchOnReconnect: true,
      // Never retry a 429 before Retry-After allows it; anything else once.
      retry: (failureCount, error) => !isRateLimited(error) && failureCount < 1,
      staleTime: 30_000,
      refetchOnWindowFocus: false,
    },
  },
});
