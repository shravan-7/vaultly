"use client";

import { useEffect, useMemo, useState } from "react";
import { useSecretSearch } from "@/lib/secrets/hooks";
import { useRouter } from "next/navigation";
import { Dialog } from "@base-ui/react/dialog";
import { Building2, KeyRound, LogOut, MonitorSmartphone, Plus, Search } from "lucide-react";
import { useSession } from "@/lib/auth";
import { useCan } from "@/lib/workspace/permissions";
import { NAV_ENTRIES } from "./nav-entries";
import { toast } from "./toast";

/**
 * CommandPalette - ⌘K into the vault
 *
 * One field over everything the shell can do: the five destinations
 * and the session action. Filtering, arrow keys, and Enter behave the
 * way every palette since Quicksilver has trained people to expect.
 * Opens from the keyboard anywhere, or from the Search row in the
 * sidebar; scopes (vault:, secret:) arrive when there is data to name.
 *
 * The query lives in PaletteBody, which mounts fresh with every
 * opening — the closed dialog unmounts its portal, so each open starts
 * clean without reset effects.
 */

const OPEN_EVENT = "vaultly:open-command-palette";

/** Raise from anywhere (triggers, future services) to open the palette. */
export function openCommandPalette() {
  window.dispatchEvent(new CustomEvent(OPEN_EVENT));
}

/**
 * The Search control that opens the palette. Two seats:
 * - "row" (default): the full-width bordered row in the sidebar (and
 *   the mobile drawer) — prompt text and the kbd chip
 * - "icon": the square icon-only seat in the collapsed rail
 */
export function CommandPaletteTrigger({ variant = "row" }: { variant?: "row" | "icon" }) {
  // Platform-modifier shown on the kbd chip; suppressed hydration so a
  // non-Mac client can relabel without a mismatch warning.
  const modKey = useMemo(
    () =>
      typeof navigator === "undefined" || /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl",
    [],
  );

  const bar = variant === "icon";

  return (
    <button
      type="button"
      onClick={openCommandPalette}
      aria-label="Search (command palette)"
      aria-keyshortcuts="Meta+K"
      className={`text-env-cream-dim border-env-line hover:bg-env-cream-faint hover:text-env-cream flex h-9 items-center gap-2.5 rounded-sm border transition-colors ${
        bar ? "size-9 justify-center" : "w-full px-3"
      }`}
    >
      <Search size={16} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
      {bar ? null : (
        <>
          <span className="flex-1 text-left text-[13px]">Search…</span>
          <kbd
            suppressHydrationWarning
            className="env-num border-env-line text-env-cream-mid rounded-sm border px-1.5 py-0.5 text-[10px]"
          >
            {modKey}K
          </kbd>
        </>
      )}
    </button>
  );
}

interface CommandItem {
  id: string;
  label: string;
  group: string;
  /** A second, quieter line of text: the vault a secret is in. */
  detail?: string;
  icon: (typeof NAV_ENTRIES)[number]["icon"];
  run: () => void;
}

export function CommandPalette() {
  const [open, setOpen] = useState(false);
  const router = useRouter();
  const { logout, logoutEverywhere } = useSession();
  const allowed = useCan();

  const items = useMemo<CommandItem[]>(
    () => [
      ...NAV_ENTRIES.filter((e) => !e.permission || allowed(e.permission)).map(
        ({ href, label, icon }) => ({
          id: href,
          label,
          group: "Go to",
          icon,
          run: () => router.push(href),
        }),
      ),
      {
        id: "/workspaces",
        label: "Workspaces",
        group: "Go to",
        icon: Building2,
        run: () => router.push("/workspaces"),
      },
      {
        id: "new-workspace",
        label: "New workspace",
        group: "Actions",
        icon: Plus,
        run: () => router.push("/workspaces?new=1"),
      },
      {
        id: "sign-out",
        label: "Sign out",
        group: "Actions",
        icon: LogOut,
        run: () => void logout(),
      },
      {
        id: "sign-out-everywhere",
        label: "Sign out everywhere",
        group: "Actions",
        icon: MonitorSmartphone,
        run: () =>
          void logoutEverywhere().catch(() =>
            toast.error(
              "Couldn't sign out everywhere",
              "You're still signed in on your devices. Try again.",
            ),
          ),
      },
    ],
    [router, logout, logoutEverywhere, allowed],
  );

  // ⌘K / Ctrl+K toggles from anywhere; triggers dispatch the open event.
  useEffect(() => {
    const onKeydown = (event: KeyboardEvent) => {
      // Shift/alt-modified variants stay with the browser - Ctrl+Shift+K
      // is the Firefox devtools console, Cmd+Opt+K is the Mac variant.
      // Only the bare modifier+K belongs to the palette.
      if (
        (event.metaKey || event.ctrlKey) &&
        !event.shiftKey &&
        !event.altKey &&
        event.key.toLowerCase() === "k"
      ) {
        event.preventDefault();
        setOpen((current) => !current);
      }
    };
    const onOpen = () => setOpen(true);
    window.addEventListener("keydown", onKeydown);
    window.addEventListener(OPEN_EVENT, onOpen);
    return () => {
      window.removeEventListener("keydown", onKeydown);
      window.removeEventListener(OPEN_EVENT, onOpen);
    };
  }, []);

  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-[59] bg-black/60" />
        <Dialog.Popup className="bg-env-ink-2 border-env-line env-shadow-paper-soft fixed top-[18%] left-1/2 z-[60] w-[min(560px,92vw)] -translate-x-1/2 rounded-sm border">
          <Dialog.Title className="sr-only">Command palette</Dialog.Title>
          <PaletteBody items={items} onDismiss={() => setOpen(false)} />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function PaletteBody({ items, onDismiss }: { items: CommandItem[]; onDismiss: () => void }) {
  const [query, setQuery] = useState("");
  const [highlight, setHighlight] = useState(0);

  const needle = query.trim().toLowerCase();
  const commands = needle
    ? items.filter((item) => item.label.toLowerCase().includes(needle))
    : items;

  // Secrets across every vault the person can open (Slice 5.4), once the
  // query has paused for a moment: names only, never values.
  const [settled, setSettled] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setSettled(query), 200);
    return () => clearTimeout(timer);
  }, [query]);
  const secretHits = useSecretSearch(settled);
  const router = useRouter();
  const secrets = useMemo<CommandItem[]>(
    () =>
      // Not while the results still belong to an earlier query: Enter would
      // open a secret that no longer matches what's typed.
      query.trim().length < 2 || settled !== query
        ? []
        : (secretHits.data?.results ?? []).map((s) => ({
            id: `secret-${s.id}`,
            label: s.label,
            detail: s.vaultName,
            group: "Secrets",
            icon: KeyRound,
            run: () => router.push(`/vaults/${s.vaultId}/secrets/${s.id}`),
          })),
    [query, settled, secretHits.data, router],
  );
  const filtered = useMemo(() => [...commands, ...secrets], [commands, secrets]);

  const runItem = (item: CommandItem) => {
    onDismiss();
    item.run();
  };

  const onInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setHighlight((h) => Math.min(h + 1, filtered.length - 1));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setHighlight((h) => Math.max(h - 1, 0));
    } else if (event.key === "Enter") {
      event.preventDefault();
      const item = filtered[highlight];
      if (item) runItem(item);
    }
  };

  return (
    <>
      <div className="border-env-line-soft flex items-center gap-3 border-b px-4">
        <Search
          size={16}
          strokeWidth={1.75}
          aria-hidden="true"
          className="text-env-cream-dim shrink-0"
        />
        <input
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setHighlight(0);
          }}
          onKeyDown={onInputKeyDown}
          placeholder="Search secrets, destinations and actions…"
          aria-label="Search commands"
          role="combobox"
          aria-expanded="true"
          aria-controls="command-listbox"
          aria-activedescendant={filtered[highlight] ? `cmd-${filtered[highlight]?.id}` : undefined}
          className="text-env-cream placeholder:text-env-cream-dim h-12 flex-1 bg-transparent text-[13px] outline-none"
        />
      </div>

      <div
        id="command-listbox"
        role="listbox"
        aria-label="Commands"
        className="max-h-[320px] overflow-y-auto p-2"
      >
        {filtered.length === 0 ? (
          <p className="text-env-cream-dim px-3 py-6 text-center text-[13px]">
            {secretHits.isFetching ? "Searching…" : `No matches for “${query.trim()}”`}
          </p>
        ) : (
          filtered.map((item, i) => {
            const showGroup = i === 0 || filtered[i - 1]?.group !== item.group;
            const ItemIcon = item.icon;
            const active = i === highlight;
            return (
              <div key={item.id}>
                {showGroup && <p className="env-label px-3 pt-2 pb-1.5">{item.group}</p>}
                <button
                  type="button"
                  role="option"
                  aria-selected={active}
                  id={`cmd-${item.id}`}
                  onMouseMove={() => setHighlight(i)}
                  onClick={() => runItem(item)}
                  className={`flex h-9 w-full items-center gap-3 rounded-sm px-3 text-left text-[13px] font-medium transition-colors ${
                    active
                      ? "bg-env-cream-faint text-env-cream"
                      : "text-env-cream-mid hover:text-env-cream"
                  }`}
                >
                  <ItemIcon
                    size={16}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className="text-env-cream-dim shrink-0"
                  />
                  <span className="min-w-0 flex-1 truncate">{item.label}</span>
                  {item.detail && (
                    <span className="env-num text-env-cream-dim shrink-0 text-[11px]">
                      {item.detail}
                    </span>
                  )}
                </button>
              </div>
            );
          })
        )}
      </div>

      <footer className="border-env-line-soft text-env-cream-dim flex items-center gap-4 border-t px-4 py-2.5">
        <span className="env-num text-[10px]">↑↓ navigate</span>
        <span className="env-num text-[10px]">↵ select</span>
        <span className="env-num text-[10px]">esc close</span>
      </footer>
    </>
  );
}
