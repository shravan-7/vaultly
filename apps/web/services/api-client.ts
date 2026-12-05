import axios from "axios";

export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

/**
 * Shared HTTP transport for the app. Deliberately free of auth concerns: the
 * session module (`lib/auth`) attaches the token + 401-recovery interceptors to
 * this instance via `SessionProvider`. Non-auth callers can use it directly.
 */
export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    "Content-Type": "application/json",
  },
  withCredentials: true,
});
