import { useEffect, useEffectEvent, useMemo, useState } from "react";
import { usePathname } from "@/lib/navigation";
import { fieldError } from "@/components/secrets/field-error";
import { copySecret } from "@/lib/clipboard";
import { useSecretSearch, useSecretsAtHand } from "@/lib/secrets/hooks";
import { mainField, secretTypeSpec } from "@/lib/secrets/types";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useVaults } from "@/lib/vaults/hooks";
import { useRouter } from "@/lib/navigation";
import { Dialog } from "@base-ui/react/dialog";
import {
  Building2,
  FolderPlus,
  Inbox,
  Keyboard,
  LogOut,
  MailPlus,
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
import { openShortcuts } from "./shortcuts-dialog";
import { sidebarButton } from "./styles";
import { toast } from "./toast";
import { confirmLeave } from "@/lib/leave-guard";
import { secretService } from "@/services/secrets";
import type { SecretAtHand } from "@/types";
import { Kbd } from "./kbd";
import { modKey } from "@/lib/mod-key";
import { toggleTheme } from "@/lib/theme-choice";

/**
 * CommandPalette - ⌘K into the vault
 *
 * People open it to get a secret, so secrets come first: with nothing typed,
 * the favorites and what was opened last; then whatever matches by name, before
 * the vaults, the actions and the pages. ⌘C copies the highlighted secret's
 * value without opening it. Opens from the keyboard anywhere, or from the
 * search button.
 *
 * The query lives in PaletteBody, which mounts fresh with every
 * opening — the closed dialog unmounts its portal, so each open starts
 * clean without reset effects.
 */

/** The most vaults a search lists; more letters narrow it down. */
const VAULT_HITS = 20;
/** The most favorites and recent secrets shown before anything is typed. */
const AT_HAND = 6;

const OPEN_EVENT = "vaultly:open-command-palette";

/** Raise from anywhere (triggers, future services) to open the palette. */
export function openCommandPalette() {
  window.dispatchEvent(new CustomEvent(OPEN_EVENT));
}

/** The search button in the sidebar and on a small screen. */
export function SearchButton() {
  return (
    <button
      type="button"
      onClick={openCommandPalette}
      aria-label="Search"
      aria-keyshortcuts="Meta+K Control+K"
      title={`Search (${modKey()} K)`}
      suppressHydrationWarning
      className={sidebarButton}
    >
      <Search size={18} strokeWidth={1.75} aria-hidden="true" />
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
  /** The secret it opens, whose value can be copied from here. */
  secret?: SecretAtHand;
  /** It keeps the page as it is, so there is no unsaved work to ask about. */
  stays?: boolean;
}

export function CommandPalette() {
  const [open, setOpen] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  const { logout, logoutEverywhere, user } = useSession();
  const allowed = useCan();
  const linksOn = useShareLinksEnabled();

  // On a vault's own pages a new secret goes in it; elsewhere the form asks.
  const onVaultRoute = pathname.match(/^\/vaults\/([0-9a-f-]{36})/);

  const items = useMemo<CommandItem[]>(
    () => [
      ...(allowed("edit_secrets")
        ? [
            {
              id: "new-secret",
              label: onVaultRoute ? "New secret in this vault" : "New secret",
              group: "Actions",
              icon: Plus,
              run: () =>
                router.push(
                  onVaultRoute ? `/vaults/${onVaultRoute[1]}/secrets/new` : "/secrets/new",
                ),
            },
          ]
        : []),
      ...(allowed("edit_secrets") && allowed("share_secrets") && linksOn
        ? [
            {
              id: "ask-for-a-secret",
              label: "Ask for a secret",
              group: "Actions",
              icon: Inbox,
              run: () => router.push("/share-links?ask=1"),
            },
          ]
        : []),
      ...(allowed("manage_members")
        ? [
            {
              id: "invite-people",
              label: "Invite people",
              group: "Actions",
              icon: MailPlus,
              run: () => router.push("/settings/members?invite=1"),
            },
          ]
        : []),
      ...(allowed("manage_vaults")
        ? [
            {
              id: "new-vault",
              label: "New vault",
              group: "Actions",
              icon: FolderPlus,
              run: () => router.push("/vaults?new=1"),
            },
          ]
        : []),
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
      {
        id: "new-workspace",
        label: "New workspace",
        group: "More",
        icon: Plus,
        run: () => router.push("/workspaces?new=1"),
      },
      {
        id: "toggle-theme",
        label: "Toggle dark or light theme",
        group: "More",
        icon: Moon,
        run: toggleTheme,
        stays: true,
      },
      {
        id: "shortcuts",
        label: "Keyboard shortcuts",
        group: "More",
        icon: Keyboard,
        run: openShortcuts,
        stays: true,
      },
      {
        id: "sign-out",
        label: "Sign out",
        group: "More",
        icon: LogOut,
        run: () => void logout(),
      },
      {
        id: "sign-out-everywhere",
        label: "Sign out everywhere",
        group: "More",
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
    [router, onVaultRoute, linksOn, logout, logoutEverywhere, allowed, user?.isInstanceAdmin],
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
          <PaletteBody
            items={items}
            mayCopy={allowed("reveal_secrets")}
            onDismiss={() => setOpen(false)}
          />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function PaletteBody({
  items,
  mayCopy,
  onDismiss,
}: {
  items: CommandItem[];
  mayCopy: boolean;
  onDismiss: () => void;
}) {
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
  const { data: atHand } = useSecretsAtHand();
  // While the results still belong to an earlier query they aren't shown, and
  // Enter waits: it would open something that doesn't match what's typed.
  const looking =
    needle.length >= 2 &&
    (settled !== query || secretHits.isPlaceholderData || secretHits.isLoading);
  const secrets = useMemo<CommandItem[]>(() => {
    const item = (group: string) => (s: SecretAtHand) => ({
      id: `secret-${s.id}`,
      label: s.label,
      detail: s.vaultName,
      group,
      icon: secretTypeSpec(s.type).icon,
      secret: s,
      run: () => router.push(`/vaults/${s.vaultId}/secrets/${s.id}`),
    });
    if (query.trim() === "") {
      const favorites = (atHand?.favorites ?? []).slice(0, AT_HAND);
      const recent = (atHand?.recent ?? []).filter((r) => !favorites.some((f) => f.id === r.id));
      return [
        ...favorites.map(item("Favorites")),
        ...recent.slice(0, AT_HAND - favorites.length).map(item("Recently opened")),
      ];
    }
    return query.trim().length < 2 || looking
      ? []
      : [
          ...(secretHits.data?.results ?? []).map(item("Secrets")),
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
        ];
  }, [query, looking, secretHits.data, atHand, router]);
  const vaults = useMemo<CommandItem[]>(
    () =>
      query.trim().length < 2 || looking
        ? []
        : (vaultHits.data?.vaults ?? []).slice(0, VAULT_HITS).map((v) => ({
            id: `vault-${v.id}`,
            label: v.name,
            group: "Vaults",
            icon: VaultIcon,
            run: () => router.push(`/vaults/${v.id}`),
          })),
    [query, looking, vaultHits.data, router],
  );
  const filtered = useMemo(() => [...secrets, ...vaults, ...commands], [commands, vaults, secrets]);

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

  // Enter pressed before the results came: open the first once they have.
  const [waiting, setWaiting] = useState(false);
  const first = filtered[0];
  const runFirst = useEffectEvent(() => first && runItem(first));
  useEffect(() => {
    if (waiting && !looking) runFirst();
  }, [waiting, looking]);

  const highlighted = filtered[highlight];
  const copyable = mayCopy ? highlighted?.secret : undefined;
  const copyHighlighted = async () => {
    if (!copyable) return;
    const field = mainField(secretTypeSpec(copyable.type));
    try {
      await copySecret(secretService.revealField(copyable.vaultId, copyable.id, field.name));
      onDismiss();
      toast.success(
        `${field.label} of ${copyable.label} copied`,
        "It leaves the clipboard in a minute.",
      );
    } catch (err) {
      toast.error("Couldn't copy", fieldError(err));
    }
  };

  const onInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    setWaiting(false);
    const input = event.currentTarget;
    if (
      (event.metaKey || event.ctrlKey) &&
      event.key.toLowerCase() === "c" &&
      copyable &&
      input.selectionStart === input.selectionEnd
    ) {
      // Selected text in the field is what they mean to copy, when there is some.
      event.preventDefault();
      void copyHighlighted();
    } else if (event.key === "ArrowDown") {
      event.preventDefault();
      setHighlight((h) => Math.min(h + 1, filtered.length - 1));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setHighlight((h) => Math.max(h - 1, 0));
    } else if (event.key === "Enter") {
      event.preventDefault();
      if (looking && highlight === 0) setWaiting(true);
      else if (highlighted) runItem(highlighted);
    }
  };

  return (
    <>
      <div className="border-border-subtle flex items-center gap-3 border-b px-4">
        <Search size={18} strokeWidth={1.75} aria-hidden="true" className="text-faint shrink-0" />
        <input
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setHighlight(0);
            setWaiting(false);
          }}
          onKeyDown={onInputKeyDown}
          placeholder="Search secrets, vaults, pages and actions"
          aria-label="Search commands"
          role="combobox"
          aria-expanded="true"
          aria-controls="command-listbox"
          aria-activedescendant={highlighted ? `cmd-${highlighted.id}` : undefined}
          className="text-foreground placeholder:text-muted-foreground h-14 flex-1 bg-transparent text-base outline-none"
        />
      </div>

      <div
        id="command-listbox"
        role="listbox"
        aria-label="Commands"
        className="max-h-[min(420px,55vh)] overflow-y-auto p-2"
      >
        {looking && filtered.length > 0 && (
          <p role="status" className="text-muted-foreground px-3 py-2 text-sm">
            Looking for secrets…
          </p>
        )}
        {filtered.length === 0 ? (
          <p className="text-muted-foreground px-3 py-6 text-center text-base">
            {looking ? "Looking…" : `No matches for “${query.trim()}”`}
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
                  className={`flex h-11 w-full items-center gap-3 rounded-lg px-3 text-left text-base font-medium transition-colors ${
                    active
                      ? "bg-muted text-foreground"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  <ItemIcon
                    size={18}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className="text-faint shrink-0"
                  />
                  <span className="min-w-0 flex-1 truncate">{item.label}</span>
                  {item.detail && (
                    <span className="text-muted-foreground shrink-0 text-sm tabular-nums">
                      {item.detail}
                    </span>
                  )}
                </button>
              </div>
            );
          })
        )}
      </div>

      <footer className="border-border-subtle text-muted-foreground flex flex-wrap items-center gap-x-5 gap-y-1.5 border-t px-4 py-3 text-sm max-sm:hidden">
        <Hint keys="↑ ↓">move</Hint>
        <Hint keys="↵">open</Hint>
        {copyable && <Hint keys={`${modKey()} C`}>copy its value</Hint>}
        <Hint keys="esc">close</Hint>
      </footer>
    </>
  );
}

function Hint({ keys, children }: { keys: string; children: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <Kbd>{keys}</Kbd>
      {children}
    </span>
  );
}
