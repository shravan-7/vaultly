"use client";

import { useFragment } from "@/hooks/use-fragment";
import { PublicShareView } from "./public-share-view";

/** The share link whose token is in the URL's fragment. */
export function ShareFromFragment() {
  const token = useFragment();
  return token === null ? null : <PublicShareView key={token} token={token} />;
}
