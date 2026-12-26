import { isAxiosError } from "axios";
import { PasskeyError } from "@/lib/auth/webauthn";
import { isRateLimited, rateLimitMessage, retryAfterSeconds } from "@/lib/rate-limit";
import { PartlyDone } from "@/lib/secrets/by-vault";
import type { ErrorResponse } from "@/types";

/**
 * Axios-error decoders for surfacing API errors in the UI. Shared by the auth
 * pages; not part of the session module (they describe server error shapes,
 * not session lifecycle).
 */

export function getErrorMessage(error: unknown): string {
  // Over the rate limit: say how long to wait, from Retry-After, whatever
  // surface shows the message.
  if (isRateLimited(error)) return rateLimitMessage(retryAfterSeconds(error));

  // Several requests, of which the first ones worked.
  if (error instanceof PartlyDone) {
    const n = error.done.length;
    return `${n} ${n === 1 ? "is" : "are"} done, the others aren't. ${getErrorMessage(error.cause)}`;
  }

  // Not from the API: the browser refused, and says why (Slice 12.2).
  if (error instanceof PasskeyError) return error.message;

  // No answer at all. After a timeout the request may still have been carried
  // out, so don't invite a blind retry.
  if (isAxiosError(error) && !error.response) {
    if (error.code === "ECONNABORTED" || error.code === "ETIMEDOUT") {
      return "The server took too long to answer. Check whether it worked before trying again.";
    }
    if (error.code === "ERR_NETWORK") {
      return "Couldn't reach the server. Check your connection and try again.";
    }
  }

  const errorData = (error as ErrorResponse).response?.data?.error;

  // `details` is an array of {field, message} by contract, but some error paths
  // omit it and a malformed response could put a non-array there. Guard with
  // Array.isArray so a raw string/object can never reach .map and throw — an
  // error formatter must never crash on an unexpected shape (it surfaced as
  // "errorData.details.map is not a function" when the API sent a string).
  if (errorData && Array.isArray(errorData.details) && errorData.details.length > 0) {
    return errorData.details
      .map((detail) => (detail.field ? `${detail.field}: ${detail.message}` : detail.message))
      .join(", ");
  }

  return errorData?.message ?? "Something went wrong. Try again in a moment.";
}

export function getErrorCode(error: unknown): string | null {
  const err = error as ErrorResponse;
  return err.response?.data?.error?.code ?? null;
}

/** The one field the error is about, when the API names it. */
export function getErrorField(error: unknown): string | null {
  return (error as ErrorResponse).response?.data?.error?.field ?? null;
}

/** Field-level validation details when the API sent them, for inline placement. */
export function getErrorDetails(error: unknown): Array<{ field: string; message: string }> | null {
  const errorData = (error as ErrorResponse).response?.data?.error;
  if (errorData && Array.isArray(errorData.details) && errorData.details.length > 0) {
    return errorData.details.filter(
      (detail): detail is { field: string; message: string } =>
        typeof detail.field === "string" && typeof detail.message === "string",
    );
  }
  return null;
}
