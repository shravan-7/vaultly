import { toast } from "@/components/app/toast";

/** How long a copied secret stays on the clipboard. */
export const CLEAR_AFTER_MS = 60_000;

/** The copied secret still to clear, or null. */
let pending: { text: string; left: boolean; timer: ReturnType<typeof setTimeout> } | null = null;

/**
 * Copies a secret's value, and clears it from the clipboard a minute later
 * (ADR-086).
 *
 * `text` may still be loading: Safari only lets a page write during the click
 * itself, and takes a promise for what isn't there yet.
 */
export async function copySecret(text: string | Promise<string>): Promise<void> {
  let writing: Promise<void> | null = null;
  if (typeof text !== "string" && typeof ClipboardItem !== "undefined") {
    const blob = text.then((value) => new Blob([value], { type: "text/plain" }));
    blob.catch(() => {}); // awaited below, as `text`
    try {
      writing = navigator.clipboard.write([new ClipboardItem({ "text/plain": blob })]);
      writing.catch(() => {}); // answered below, once the value is known
    } catch {
      writing = null; // a browser whose ClipboardItem takes no promises
    }
  }
  const value = await text;
  try {
    if (!writing) throw new Error("not written yet");
    await writing;
  } catch {
    await navigator.clipboard.writeText(value);
  }
  watch(value);
}

/** Something else was copied: what's on the clipboard now isn't ours to clear. */
export function forgetCopiedSecret(): void {
  if (!pending) return;
  clearTimeout(pending.timer);
  pending = null;
  window.removeEventListener("blur", onBlur);
  window.removeEventListener("focus", onReturn);
  document.removeEventListener("copy", forgetCopiedSecret);
  document.removeEventListener("cut", forgetCopiedSecret);
}

function watch(text: string) {
  forgetCopiedSecret();
  pending = { text, left: false, timer: setTimeout(() => void settle(), CLEAR_AFTER_MS) };
  window.addEventListener("blur", onBlur);
  document.addEventListener("copy", forgetCopiedSecret);
  document.addEventListener("cut", forgetCopiedSecret);
}

function onBlur() {
  if (pending) pending.left = true;
}

function onReturn() {
  window.removeEventListener("focus", onReturn);
  void settle();
}

/**
 * Time's up. A page may write to the clipboard only while it has the focus,
 * so elsewhere this waits for the reader's return. By then they may have
 * copied something else: it's cleared if it can be seen to be ours, and
 * otherwise the reader decides.
 */
async function settle() {
  const copied = pending;
  if (!copied) return;
  if (!document.hasFocus()) {
    window.addEventListener("focus", onReturn);
    return;
  }
  const ours = copied.left ? await stillHolds(copied.text) : true;
  if (pending !== copied) return; // copied again meanwhile
  forgetCopiedSecret();
  if (ours) await clear(true);
  else if (ours === null) {
    toast.offer(
      "The value you copied may still be on the clipboard",
      "Vaultly can't tell whether you copied something else since.",
      { label: "Clear the clipboard", onClick: () => void clear() },
    );
  }
}

/** Whether the clipboard holds `text`; null when the browser won't say unasked. */
async function stillHolds(text: string): Promise<boolean | null> {
  try {
    const { state } = await navigator.permissions.query({
      name: "clipboard-read" as PermissionName,
    });
    if (state !== "granted") return null;
    return (await navigator.clipboard.readText()) === text;
  } catch {
    return null;
  }
}

/**
 * Empties the clipboard. By itself (`unasked`) only Chrome lets a page do that:
 * Firefox and Safari want a click, so there it's offered.
 */
async function clear(unasked = false) {
  try {
    await navigator.clipboard.writeText("");
    toast.info("Clipboard cleared", "The value you copied isn't on it any more.");
  } catch {
    if (unasked) {
      toast.offer(
        "The value you copied is still on the clipboard",
        "Your browser lets Vaultly clear it only when you ask.",
        { label: "Clear the clipboard", onClick: () => void clear() },
      );
      return;
    }
    toast.error("Couldn't clear the clipboard", "Copy something else to replace the value on it.");
  }
}
