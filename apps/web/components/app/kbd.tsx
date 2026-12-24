import { cn } from "@/lib/utils";

/**
 * Kbd - a key cap, the shared hint chip
 *
 * The same chip announces the palette's ⌘K and the lists' "/" — one
 * shape for "the keyboard can do this". Consumed as an icon/decoration:
 * the shortcut itself belongs to the input's label or the trigger's
 * aria-keyshortcuts.
 */
export function Kbd({ className, ...props }: React.ComponentPropsWithoutRef<"kbd">) {
  return (
    <kbd
      aria-hidden="true"
      className={cn(
        "border-border text-muted-foreground rounded-md border px-1.5 py-0.5 font-mono text-[12px] tabular-nums",
        className,
      )}
      {...props}
    />
  );
}
