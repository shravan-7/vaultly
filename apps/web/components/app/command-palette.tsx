"use client";

import { useEffect, useMemo, useState } from "react";
import { usePathname } from "next/navigation";
import { useSecretSearch } from "@/lib/secrets/hooks";
import { useVaults } from "@/lib/vaults/hooks";
import { useRouter } from "next/navigation";
import { Dialog } from "@base-ui/react/dialog";
import {
  ArrowUpDown,
  Building2,
  CornerDownLeft,
  KeyRound,
  LogOut,
  MonitorSmartphone,
  Moon,
  Plus,
  Search,
  Vault as VaultIcon,
} from "lucide-react";
import { useSession } from "@/lib/auth";
import { useCan } from "@/lib/workspace/permissions";
import { NAV_ENTRIES, showNavEntry } from "./nav-entries";
import { SETTINGS_SECTIONS } from "./settings-nav";
import { toast } from "./toast";
import { confirmLeave } from "@/lib/leave-guard";
import { toggleTheme } from "@/lib/theme-choice";

/**
 * CommandPalette - ⌘K into the vault
 *
 * One field over everything the shell can do: the destinations, the
 * create actions (vault, and a secret when a vault is on screen), the
 * theme flip, the session actions — and, once a query settles, the
 * vaults and secrets that match it by name. Filtering, arrow keys, and Enter
 * behave the way every palette since Quicksilver has trained people to
 * expect. Opens from the keyboard anywhere, or from the Search row in
 * the sidebar; scopes (vault:, secret:) arrive when there is data to name.
 *
 * The query lives in PaletteBody, which mounts fresh with every
 * opening — the closed dialog unmounts its portal, so each open starts
 * clean without reset effects.
 */

/** The most vaults a search lists; more letters narrow it down. */
const VAULT_HITS = 20;

const OPEN_EVENT = "vaultly:open-command-palette";

/** Raise from anywhere (triggers, future services) to open the palette. */
export function openCommandPalette() {
  window.dispatchEvent(new CustomEvent(OPEN_EVENT));
}

/**
 * The Search control that opens the palette. Two seats:
 * - "row" (default): the full-width bordered row in the sidebar (and
 * the mobile drawer) — prompt text and the kbd chip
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
      aria-label={bar ? "Search" : undefined}
      aria-keyshortcuts="Meta+K"
      className={`text-faint border-border hover:bg-muted hover:text-foreground flex h-9 items-center gap-2.5 rounded-lg border transition-colors ${
        bar ? "size-10 shrink-0 justify-center" : "min-h-9 w-full px-3"
      }`}
    >
      <Search size={16} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
      {bar ? null : (
        <>
          <span className="flex-1 text-left text-[13px]">Search</span>
          <kbd
            aria-hidden="true"
            suppressHydrationWarning
            className="border-border text-muted-foreground rounded-md border px-1.5 py-0.5 font-mono text-[12px] tabular-nums"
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
  /** Another name it's found by. */
  alias?: string | undefined;
  /** A second, quieter line of text: the vault a secret is in. */
  detail?: string;
  icon: (typeof NAV_ENTRIES)[number]["icon"];
  run: () => void;
  /** It keeps the page as it is, so there is no unsaved work to ask about. */
  stays?: boolean;
}

export function CommandPalette() {
  const [open, setOpen] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  const { logout, logoutEverywhere, user } = useSession();
  const allowed = useCan();

  // A secret can only be created inside a vault: the action appears when
  // the palette opens on a vault's own routes.
  const onVaultRoute = pathname.match(/^\/vaults\/([0-9a-f-]{36})/);

  const items = useMemo<CommandItem[]>(
    () => [
      ...NAV_ENTRIES.filter((e) => showNavEntry(e, allowed, user?.isInstanceAdmin === true)).map(
        ({ href, label, icon, alias }) => ({
          id: href,
          label,
          alias,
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
      ...SETTINGS_SECTIONS.filter((s) => !s.needs || allowed(s.needs)).map(
        ({ href, label, icon }) => ({
          id: href,
          label,
          group: "Settings",
          icon,
          run: () => router.push(href),
        }),
      ),
      ...(allowed("manage_vaults")
        ? [
            {
              id: "new-vault",
              label: "New vault",
              group: "Actions",
              icon: Plus,
              run: () => router.push("/vaults?new=1"),
            },
          ]
        : []),
      ...(onVaultRoute && allowed("edit_secrets")
        ? [
            {
              id: "new-secret",
              label: "New secret in this vault",
              group: "Actions",
              icon: KeyRound,
              run: () => router.push(`/vaults/${onVaultRoute[1]}/secrets/new`),
            },
          ]
        : []),
      {
        id: "new-workspace",
        label: "New workspace",
        group: "Actions",
        icon: Plus,
        run: () => router.push("/workspaces?new=1"),
      },
      {
        id: "toggle-theme",
        label: "Toggle dark or light theme",
        group: "Actions",
        icon: Moon,
        run: toggleTheme,
        stays: true,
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
    [router, onVaultRoute, logout, logoutEverywhere, allowed, user?.isInstanceAdmin],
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
        <Dialog.Backdrop className="bg-backdrop fixed inset-0 z-[59]" />
        <Dialog.Popup className="bg-panel border-border shadow-card fixed top-[18%] left-1/2 z-[60] w-[min(560px,92vw)] -translate-x-1/2 rounded-xl border">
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
    ? items.filter((item) => `${item.label}\n${item.alias ?? ""}`.toLowerCase().includes(needle))
    : items;

  // Secrets across every vault the person can open (Slice 5.4), once the
  // query has paused for a moment: names only, never values.
  const [settled, setSettled] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setSettled(query), 200);
    return () => clearTimeout(timer);
  }, [query]);
  const secretHits = useSecretSearch(settled);
  // Asked of the API: a workspace can have more vaults than one page.
  const vaultHits = useVaults(settled.trim(), settled.trim().length >= 2);
  const router = useRouter();
  const secrets = useMemo<CommandItem[]>(
    () =>
      // Not while the results still belong to an earlier query: Enter would
      // open a secret that no longer matches what's typed.
      query.trim().length < 2 || settled !== query
        ? []
        : [
            ...(secretHits.data?.results ?? []).map((s) => ({
              id: `secret-${s.id}`,
              label: s.label,
              detail: s.vaultName,
              group: "Secrets",
              icon: KeyRound,
              run: () => router.push(`/vaults/${s.vaultId}/secrets/${s.id}`),
            })),
            ...(secretHits.data?.nextCursor
              ? [
                  {
                    id: "all-secrets",
                    label: `All secrets matching “${query.trim()}”`,
                    group: "Secrets",
                    icon: Search,
                    run: () => router.push(`/secrets?q=${encodeURIComponent(query.trim())}`),
                  },
                ]
              : []),
          ],
    [query, settled, secretHits.data, router],
  );
  const vaults = useMemo<CommandItem[]>(
    () =>
      query.trim().length < 2 || settled !== query
        ? []
        : (vaultHits.data?.vaults ?? []).slice(0, VAULT_HITS).map((v) => ({
            id: `vault-${v.id}`,
            label: v.name,
            group: "Vaults",
            icon: VaultIcon,
            run: () => router.push(`/vaults/${v.id}`),
          })),
    [query, settled, vaultHits.data, router],
  );
  const filtered = useMemo(() => [...commands, ...vaults, ...secrets], [commands, vaults, secrets]);

  // Keep the highlighted row in view as the arrow keys move it.
  const highlightedId = filtered[highlight]?.id;
  useEffect(() => {
    if (highlightedId)
      document.getElementById(`cmd-${highlightedId}`)?.scrollIntoView({ block: "nearest" });
  }, [highlightedId]);

  const runItem = (item: CommandItem) => {
    onDismiss();
    if (item.stays) item.run();
    else confirmLeave(item.run);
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
      <div className="border-border-subtle flex items-center gap-3 border-b px-4">
        <Search size={16} strokeWidth={1.75} aria-hidden="true" className="text-faint shrink-0" />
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
          className="text-foreground placeholder:text-faint h-12 flex-1 bg-transparent text-[13px] outline-none"
        />
      </div>

      <div
        id="command-listbox"
        role="listbox"
        aria-label="Commands"
        className="max-h-[320px] overflow-y-auto p-2"
      >
        {filtered.length === 0 ? (
          <p className="text-faint px-3 py-6 text-center text-[13px]">
            {secretHits.isFetching ? "Searching…" : `No matches for “${query.trim()}”`}
          </p>
        ) : (
          filtered.map((item, i) => {
            const showGroup = i === 0 || filtered[i - 1]?.group !== item.group;
            const ItemIcon = item.icon;
            const active = i === highlight;
            return (
              <div key={item.id}>
                {showGroup && <p className="microcap px-3 pt-2 pb-1.5">{item.group}</p>}
                <button
                  type="button"
                  role="option"
                  aria-selected={active}
                  id={`cmd-${item.id}`}
                  onMouseMove={() => setHighlight(i)}
                  onClick={() => runItem(item)}
                  className={`flex h-9 w-full items-center gap-3 rounded-sm px-3 text-left text-[13px] font-medium transition-colors ${
                    active
                      ? "bg-muted text-foreground"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  <ItemIcon
                    size={16}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className="text-faint shrink-0"
                  />
                  <span className="min-w-0 flex-1 truncate">{item.label}</span>
                  {item.detail && (
                    <span className="text-faint shrink-0 font-mono text-[13px] tabular-nums">
                      {item.detail}
                    </span>
                  )}
                </button>
              </div>
            );
          })
        )}
      </div>

      <footer className="border-border-subtle text-faint flex items-center gap-4 border-t px-4 py-2.5">
        <span className="flex items-center gap-1.5 font-mono text-[13px] tabular-nums">
          <ArrowUpDown size={11} strokeWidth={1.75} aria-hidden="true" />
          navigate
        </span>
        <span className="flex items-center gap-1.5 font-mono text-[13px] tabular-nums">
          <CornerDownLeft size={11} strokeWidth={1.75} aria-hidden="true" />
          select
        </span>
        <span className="font-mono text-[13px] tabular-nums">esc close</span>
      </footer>
    </>
  );
}
