import type { AnchorHTMLAttributes, MouseEvent, Ref } from "react";
import { useRouter, type RegisteredRouter } from "@tanstack/react-router";

type AppRouter = RegisteredRouter;

type LinkProps = AnchorHTMLAttributes<HTMLAnchorElement> & {
  href: string;
  replace?: boolean;
  scroll?: boolean;
  ref?: Ref<HTMLAnchorElement> | undefined;
};

/**
 * A link. One to a page of the app opens it without loading everything again,
 * and gets the page's code when it's pointed at. Any other is a plain link.
 */
export function Link({
  href,
  replace = false,
  scroll = true,
  onClick,
  onPointerEnter,
  ...props
}: LinkProps) {
  // Without a router, in a component test, every link is a plain one.
  const router = useRouter({ warn: false }) as AppRouter | undefined;
  const inApp =
    router !== undefined && href.startsWith("/") && !props.target && props.download === undefined;

  const go = (event: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(event);
    if (!inApp || event.defaultPrevented || event.button !== 0) return;
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    void router.navigate({ href, replace, resetScroll: scroll });
  };

  return (
    <a
      {...props}
      href={href}
      onClick={go}
      onPointerEnter={(event) => {
        onPointerEnter?.(event);
        // The page's code, before the click.
        if (inApp) {
          void router.preloadRoute({ to: new URL(href, window.location.origin).pathname });
        }
      }}
    />
  );
}
