import { Fragment, useEffect, useState } from "react";
import { useShortcut } from "@/hooks/use-shortcut";
import { modKey } from "@/lib/mod-key";
import { Kbd } from "./kbd";
import { Modal } from "./modal";

const OPEN_EVENT = "vaultly:open-shortcuts";

/** Raise from anywhere to show the list. */
export function openShortcuts() {
  window.dispatchEvent(new CustomEvent(OPEN_EVENT));
}

/** Every key the app listens for, by where it works. */
const shortcuts = (): { where: string; keys: { keys: string[]; does: string }[] }[] => [
  {
    where: "Anywhere",
    keys: [
      { keys: [modKey(), "K"], does: "Find a secret, a vault, a page or an action" },
      { keys: ["?"], does: "Show this list" },
    ],
  },
  {
    where: "In a list of secrets or vaults",
    keys: [{ keys: ["/"], does: "Search the list" }],
  },
  {
    where: `In the search that ${modKey()} K opens`,
    keys: [
      { keys: ["↑", "↓"], does: "Move through the results" },
      { keys: ["Enter"], does: "Open the highlighted one" },
      { keys: [modKey(), "C"], does: "Copy the highlighted secret's value" },
      { keys: ["Esc"], does: "Close" },
    ],
  },
];

/**
 * ShortcutsDialog - what the keyboard can do
 *
 * Opens with "?", from the user menu and from the command palette.
 */
export function ShortcutsDialog() {
  const [open, setOpen] = useState(false);
  useShortcut("?", () => setOpen(true));
  useEffect(() => {
    const onOpen = () => setOpen(true);
    window.addEventListener(OPEN_EVENT, onOpen);
    return () => window.removeEventListener(OPEN_EVENT, onOpen);
  }, []);

  return (
    <Modal open={open} onOpenChange={setOpen} title="Keyboard shortcuts">
      <div className="space-y-6">
        {shortcuts().map(({ where, keys }) => (
          <section key={where}>
            <h3 className="text-muted-foreground text-sm font-medium">{where}</h3>
            <dl className="mt-2 grid grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-3 text-base">
              {keys.map(({ keys: caps, does }) => (
                <Fragment key={does}>
                  <dt className="text-foreground">{does}</dt>
                  <dd className="flex items-center justify-end gap-1.5">
                    {caps.map((cap) => (
                      <Kbd key={cap} aria-hidden={false}>
                        {cap}
                      </Kbd>
                    ))}
                  </dd>
                </Fragment>
              ))}
            </dl>
          </section>
        ))}
      </div>
    </Modal>
  );
}
