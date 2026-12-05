"use client";

import { Dialog } from "@base-ui/react/dialog";
import { X } from "lucide-react";

/**
 * Modal - a sheet lifted off the ink for one focused task
 *
 * The app's dialog frame: backdrop, a titled panel, and a close control.
 * Focus is trapped and Escape closes (Base UI Dialog). Content decides its
 * own actions row.
 */

interface ModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: React.ReactNode;
  children: React.ReactNode;
  width?: "sm" | "md" | "lg";
}

const WIDTHS = {
  sm: "w-[min(420px,92vw)]",
  md: "w-[min(520px,92vw)]",
  lg: "w-[min(680px,94vw)]",
} as const;

export function Modal({
  open,
  onOpenChange,
  title,
  description,
  children,
  width = "md",
}: ModalProps) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-[59] bg-black/60" />
        <Dialog.Popup
          className={`bg-env-ink-2 border-env-line env-shadow-paper-soft fixed top-1/2 left-1/2 z-[60] max-h-[90dvh] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-sm border p-6 ${WIDTHS[width]}`}
        >
          <div className="flex items-start justify-between gap-4">
            <div className="min-w-0">
              <Dialog.Title className="text-env-cream text-[17px] font-semibold tracking-[-0.01em]">
                {title}
              </Dialog.Title>
              {description && (
                <Dialog.Description className="text-env-cream-mid mt-1.5 text-[13.5px] leading-relaxed">
                  {description}
                </Dialog.Description>
              )}
            </div>
            <Dialog.Close
              aria-label="Close"
              className="text-env-cream-dim hover:bg-env-cream-faint hover:text-env-cream -m-1.5 flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors"
            >
              <X size={15} strokeWidth={1.75} aria-hidden="true" />
            </Dialog.Close>
          </div>
          <div className="mt-6">{children}</div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
