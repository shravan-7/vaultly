import { useFragment } from "@/hooks/use-fragment";
import { SendSecretView } from "./send-secret-view";

/** The request whose token is in the URL's fragment. */
export function SendFromFragment() {
  const token = useFragment();
  return <SendSecretView key={token} token={token} />;
}
