"use client";

import { Star } from "lucide-react";
import { buttonStyles, toast } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { useSecretsAtHand, useSetFavorite } from "@/lib/secrets/hooks";

/** Keeps a secret on your dashboard, or takes it off (ADR-091). Yours alone. */
export function FavoriteButton({ secretId }: { secretId: string }) {
  const atHand = useSecretsAtHand();
  const set = useSetFavorite(secretId);
  if (!atHand.data) return null;
  const favorite = atHand.data.favorites.some((s) => s.id === secretId);
  return (
    <button
      type="button"
      aria-pressed={favorite}
      disabled={set.isPending}
      className={buttonStyles.ghost}
      onClick={() =>
        set.mutate(!favorite, {
          onError: (err) => toast.error("Couldn't change your favorites", getErrorMessage(err)),
        })
      }
    >
      <Star
        size={14}
        strokeWidth={1.75}
        aria-hidden="true"
        className={favorite ? "text-sage fill-current" : ""}
      />
      Favorite
    </button>
  );
}
