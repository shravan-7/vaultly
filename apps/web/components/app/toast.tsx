"use client";

import { Toast } from "@base-ui/react/toast";
import { Check, CircleAlert, Info, X } from "lucide-react";

/**
 * Toaster - the app's feedback channel
 *
 * One imperative manager so any code (pages, services, interceptors)
 * can raise a toast without prop drilling: toast.success("Saved"),
 * toast.error("Failed", "The vault was not changed."). Bottom-right,
 * auto-dismissing, dismissible, announced politely; errors announce
 * urgently.
 *
 * Ink discipline follows the world's red rule: success carries a
 * check, errors stay neutral (they are corrections, not
 * irreversible facts). The day a destructive action confirms something
 * that cannot be undone, THAT toast may wear red.
 */

const manager = Toast.createToastManager();

export const toast = {
  success: (title: string, description?: string) =>
    manager.add({ title, description, type: "success" }),
  /** An `id` replaces a toast with the same id instead of stacking another. */
  error: (title: string, description?: string, id?: string) =>
    manager.add({ id, title, description, type: "error", priority: "high" }),
  info: (title: string, description?: string) => manager.add({ title, description, type: "info" }),
  /** Something the reader may do about it; it waits longer to be read. */
  offer: (title: string, description: string, action: { label: string; onClick: () => void }) => {
    const id: string = manager.add({
      title,
      description,
      type: "info",
      timeout: 30_000,
      actionProps: {
        children: action.label,
        onClick: () => {
          manager.close(id);
          action.onClick();
        },
      },
    });
  },
};

const TYPE_ICON = {
  success: Check,
  error: CircleAlert,
  info: Info,
} as const;

export function Toaster() {
  return (
    <Toast.Provider toastManager={manager} limit={3}>
      <ToastList />
    </Toast.Provider>
  );
}

/**
 * Reads the manager from context: must sit inside the Provider. The newest is
 * at the bottom, and only the messages themselves take clicks, not the space
 * around them.
 */
function ToastList() {
  const { toasts } = Toast.useToastManager();

  return (
    <Toast.Portal>
      <Toast.Viewport
        data-print-hide
        aria-label="Messages"
        className="pointer-events-none fixed right-4 bottom-4 z-[70] flex w-80 max-w-[calc(100vw-2rem)] flex-col-reverse gap-2"
      >
        {toasts.map((t) => {
          const Icon = TYPE_ICON[(t.type as keyof typeof TYPE_ICON) ?? "info"] ?? Info;
          return (
            <Toast.Root
              key={t.id}
              toast={t}
              swipeDirection={["right", "down"]}
              className="bg-panel border-border shadow-card pointer-events-auto [transform:translate(var(--toast-swipe-movement-x),var(--toast-swipe-movement-y))] rounded-xl border transition-[opacity,transform] duration-200 data-ending-style:opacity-0 data-limited:hidden data-starting-style:translate-y-2 data-starting-style:opacity-0 motion-reduce:transition-none"
            >
              <Toast.Content className="flex items-start gap-3 p-4">
                <Icon
                  size={18}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-muted-foreground mt-0.5 shrink-0"
                />
                <div className="min-w-0 flex-1">
                  <Toast.Title className="text-foreground text-sm leading-snug font-semibold">
                    {t.title}
                  </Toast.Title>
                  {t.description ? (
                    <Toast.Description className="text-muted-foreground mt-0.5 text-sm leading-relaxed">
                      {t.description}
                    </Toast.Description>
                  ) : null}
                  {t.actionProps && (
                    <Toast.Action className="text-foreground mt-2 text-sm font-medium underline underline-offset-4" />
                  )}
                </div>
                <Toast.Close
                  aria-label="Dismiss"
                  className="text-faint hover:bg-muted hover:text-foreground -m-1.5 flex size-7 shrink-0 items-center justify-center rounded-sm transition-colors"
                >
                  <X size={17} strokeWidth={1.75} aria-hidden="true" />
                </Toast.Close>
              </Toast.Content>
            </Toast.Root>
          );
        })}
      </Toast.Viewport>
    </Toast.Portal>
  );
}
