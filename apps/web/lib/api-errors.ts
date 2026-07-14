import type { ErrorResponse } from "@/types";

/**
 * Axios-error decoders for surfacing API errors in the UI. Shared by the auth
 * pages; not part of the session module (they describe server error shapes,
 * not session lifecycle).
 */

export function getErrorMessage(error: unknown): string {
  const err = error as ErrorResponse;
  const errorData = err.response?.data?.error;

  if (errorData?.details && errorData.details.length > 0) {
    return errorData.details.map((detail) => `${detail.field}: ${detail.message}`).join(", ");
  }

  return errorData?.message ?? "An unexpected error occurred";
}

export function getErrorCode(error: unknown): string | null {
  const err = error as ErrorResponse;
  return err.response?.data?.error?.code ?? null;
}
