import axios from "axios";
import { useAuthStore } from "@/app/store/auth";

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    "Content-Type": "application/json",
  },
  withCredentials: true,
});

apiClient.interceptors.request.use((config) => {
  // Add access token from memory to Authorization header
  // This runs on client-side where we have access to Zustand store
  if (typeof window !== "undefined") {
    const accessToken = useAuthStore.getState().accessToken;
    if (accessToken) {
      config.headers.Authorization = `Bearer ${accessToken}`;
    }
  }
  return config;
});

apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      // Token expired or invalid - let middleware handle refresh
      // Don't redirect here, middleware will catch it
    }
    return Promise.reject(error);
  }
);
