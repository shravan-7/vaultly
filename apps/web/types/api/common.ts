/**
 * Standard API response envelope used across all endpoints.
 * Matches the backend API specification.
 */
export interface ApiResponse<T> {
  data: T | null;
  meta: Record<string, unknown> | null;
  error: ApiError | null;
}

/**
 * Standard error shape returned by the API.
 */
export interface ApiError {
  code: string;
  message: string;
  field?: string | null;
  details?: Array<{ field: string; message: string }>;
}

/**
 * Axios-wrapped error response type for client-side error handling.
 */
export interface ErrorResponse {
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
