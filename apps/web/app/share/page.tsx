import { ShareFromFragment } from "@/components/shares/share-from-fragment";

/** Opens /share#<token>: the browser never sends what follows the # (ADR-086). */
export default function SharePage() {
  return <ShareFromFragment />;
}
