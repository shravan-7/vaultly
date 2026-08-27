import { QueryClient } from "@tanstack/react-query";

/**
 * The app's shared query client. A module singleton so non-React code
 * (the workspace header interceptor) can read cached data synchronously.
 *
 * Retries are kept low and refetch-on-focus off: the API is a local
 * service, and a failed background fetch should fail quietly once.
 */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      staleTime: 30_000,
      refetchOnWindowFocus: false,
    },
  },
});
