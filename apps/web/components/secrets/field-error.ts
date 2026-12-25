import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { CodeError } from "./one-time-code";

/** Why one field couldn't be had, in words. */
export function fieldError(err: unknown): string {
  if (err instanceof CodeError) return err.message;
  if (err instanceof DOMException) return "Your browser blocked it. Open the secret to copy it.";
  return getErrorCode(err) === "not_found"
    ? "This secret has no value there."
    : getErrorMessage(err);
}
