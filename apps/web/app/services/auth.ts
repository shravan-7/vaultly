import { apiClient } from "./api-client";
import type { User } from "@/app/store/auth";

interface LoginRequest {
  email: string;
  password: string;
}

interface RegisterRequest {
  email: string;
  password: string;
  fullName: string;
}

interface LoginResponse {
  data: {
    accessToken: string;
    user: User;
  };
}

interface RegisterResponse {
  data: {
    user: User;
    message: string;
  };
}

interface RefreshResponse {
  data: {
    accessToken: string;
    expiresAt: string;
  };
}

interface ErrorResponse {
  response?: {
    data?: {
      error?: {
        code: string;
        message: string;
        field?: string | null;
        details?: Array<{ field: string; message: string }>;
      };
    };
  };
}

export const authService = {
  async login(credentials: LoginRequest): Promise<LoginResponse> {
    const response = await apiClient.post<LoginResponse>(
      "/auth/login",
      credentials
    );
    return response.data;
  },

  async register(data: RegisterRequest): Promise<RegisterResponse> {
    const response = await apiClient.post<RegisterResponse>(
      "/auth/register",
      data
    );
    return response.data;
  },

  async logout(): Promise<void> {
    await apiClient.post("/auth/logout");
  },

  async refreshToken(): Promise<string> {
    // Refresh token is sent via HttpOnly cookie by the backend
    // No request body needed - cookie is automatically sent
    const response = await apiClient.post<RefreshResponse>(
      "/auth/refresh",
      {} // Empty body - refresh token comes from cookie
    );
    return response.data.data.accessToken;
  },

  getErrorMessage(error: unknown): string {
    const err = error as ErrorResponse;
    const errorData = err.response?.data?.error;

    if (errorData?.details && errorData.details.length > 0) {
      return errorData.details
        .map((d) => `${d.field}: ${d.message}`)
        .join(", ");
    }

    return errorData?.message || "An unexpected error occurred";
  },

  getErrorCode(error: unknown): string | null {
    const err = error as ErrorResponse;
    return err.response?.data?.error?.code || null;
  },
};
