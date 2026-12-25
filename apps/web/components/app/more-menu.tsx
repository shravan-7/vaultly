"use client";

import { Menu } from "@base-ui/react/menu";
import { Ellipsis, type LucideIcon } from "lucide-react";
import { buttonStyles } from "./styles";

export interface MoreItem {
  label: string;
  icon: LucideIcon;
  onSelect: () => void;
  disabled?: boolean;
}

export const menuPopup = "bg-panel border-border shadow-card min-w-48 rounded-lg border p-1.5";
export const menuItem =
  "text-foreground data-[highlighted]:bg-muted flex h-11 cursor-pointer items-center gap-3 rounded-sm px-3 text-base font-medium outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60";

/** What else a page can do, behind one button: the page keeps one main action. */
export function MoreMenu({ items }: { items: MoreItem[] }) {
  if (items.length === 0) return null;
  return (
    <Menu.Root>
      <Menu.Trigger className={buttonStyles.outline}>
        <Ellipsis size={17} strokeWidth={1.75} aria-hidden="true" />
        More
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={6} className="z-50">
          <Menu.Popup className={menuPopup}>
            {items.map(({ label, icon: Icon, onSelect, disabled }) => (
              <Menu.Item
                key={label}
                onClick={onSelect}
                disabled={disabled ?? false}
                className={menuItem}
              >
                <Icon
                  size={17}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-muted-foreground"
                />
                {label}
              </Menu.Item>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
