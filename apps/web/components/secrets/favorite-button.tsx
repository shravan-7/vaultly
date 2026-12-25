"use client";

import { Star } from "lucide-react";
import { buttonStyles, toast } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { useSecretsAtHand, useSetFavorite } from "@/lib/secrets/hooks";

/** Keeps a secret on your dashboard, or takes it off (ADR-091). Yours alone. */
export function FavoriteButton({
  secretId,
  label,
}: {
  secretId: string;
  /** In a list: the secret's name, said but not shown. Only the star is. */
  label?: string;
}) {
  const atHand = useSecretsAtHand();
  const set = useSetFavorite(secretId);
  if (!atHand.data) return null;
  const favorite = atHand.data.favorites.some((s) => s.id === secretId);
  return (
    <button
      type="button"
      aria-pressed={favorite}
      disabled={set.isPending}
      aria-label={label && `Favorite: ${label}`}
      title={label && (favorite ? "Remove from favorites" : "Add to favorites")}
      className={
        label
          ? "text-muted-foreground hover:text-foreground hover:bg-background flex size-10 shrink-0 items-center justify-center rounded-lg transition-colors"
          : buttonStyles.ghost
      }
      onClick={() =>
        set.mutate(!favorite, {
          onError: (err) => toast.error("Couldn't change your favorites", getErrorMessage(err)),
        })
      }
    >
      <Star
        size={17}
        strokeWidth={1.75}
        aria-hidden="true"
        className={favorite ? "text-brand fill-current" : ""}
      />
      {!label && "Favorite"}
    </button>
  );
}
