import { useState } from "react";
import { Menu } from "@base-ui/react/menu";
import { ChevronDown, ExternalLink } from "lucide-react";
import { CopyButton } from "@/components/app/copy-button";
import { menuItem, menuPopup } from "@/components/app/more-menu";
import { useRevealField, useSecretOutline } from "@/lib/secrets/hooks";
import { websiteHref } from "@/lib/secrets/ready-to-use";
import { mainField, secretTypeSpec } from "@/lib/secrets/types";
import { fieldError } from "./field-error";
import { useSecretActions, type ActionTarget } from "./use-secret-actions";

/**
 * CopySecret - use a secret from where it's listed
 *
 * The button copies the value it's kept for. The menu beside it has the rest:
 * the username, the one-time code, the website, or the parts put together.
 */
export function CopySecret({
  secret,
  className = "",
}: {
  secret: ActionTarget;
  className?: string;
}) {
  const { mutateAsync: revealField } = useRevealField(secret.vaultId, secret.id);
  const main = mainField(secretTypeSpec(secret.type));
  return (
    <span className="flex items-center">
      <CopyButton
        secret
        value={() => revealField(main.name)}
        what={`${main.label.toLowerCase()} of ${secret.label}`}
        explain={fieldError}
        className={className}
      />
      {/* A note is one value, and the button has it. The gap keeps rows in line. */}
      {secret.type === "secure_note" ? (
        <span className="w-7.5 shrink-0 lg:w-5.5" />
      ) : (
        <CopyMenu secret={secret} className={className} />
      )}
    </span>
  );
}

function CopyMenu({ secret, className }: { secret: ActionTarget; className: string }) {
  const [open, setOpen] = useState(false);
  const { data: outline, isError } = useSecretOutline(secret.vaultId, secret.id, open);
  const { fields, ready } = useSecretActions(secret, outline);
  const website = websiteHref(outline?.find((f) => !f.custom && f.name === "url")?.value ?? "");
  return (
    <Menu.Root open={open} onOpenChange={setOpen}>
      <Menu.Trigger
        aria-label={`More to copy from ${secret.label}`}
        className={`text-muted-foreground hover:text-foreground hover:bg-muted -ml-1.5 flex h-11 w-9 shrink-0 items-center justify-center rounded-lg transition-colors lg:h-10 lg:w-7 ${className}`}
      >
        <ChevronDown size={15} strokeWidth={1.75} aria-hidden="true" />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={6} className="z-50">
          <Menu.Popup className={`${menuPopup} max-h-(--available-height) overflow-y-auto`}>
            {!outline && (
              <p role="status" className="text-muted-foreground px-3 py-2.5 text-base">
                {isError ? "Couldn't load what it holds." : "Loading…"}
              </p>
            )}
            {[...fields, ...ready].map(({ label, icon: Icon, run }) => (
              <Menu.Item key={label} className={menuItem} onClick={() => void run()}>
                <Icon
                  size={17}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-muted-foreground shrink-0"
                />
                {label}
              </Menu.Item>
            ))}
            {website && (
              <Menu.Item
                className={menuItem}
                render={<a href={website} target="_blank" rel="noopener noreferrer" />}
              >
                <ExternalLink
                  size={17}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-muted-foreground shrink-0"
                />
                Open website
              </Menu.Item>
            )}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
