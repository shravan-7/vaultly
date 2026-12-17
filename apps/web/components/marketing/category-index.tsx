"use client";

import { useEffect, useState } from "react";

/**
 * CategoryIndex - the features page's sticky section index
 *
 * Grounded (the page scrolls under it, not through it), tall enough to
 * tap, and honest about where you are: an IntersectionObserver marks the
 * section in view, reading in sage with aria-current. The ordinals are
 * decoration and hidden from the accessible name.
 */
export function CategoryIndex({
  categories,
}: {
  categories: Array<{ id: string; title: string }>;
}) {
  const [active, setActive] = useState<string | null>(null);

  useEffect(() => {
    const sections = categories
      .map((c) => document.getElementById(c.id))
      .filter((el): el is HTMLElement => el !== null);
    if (sections.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        // The last section intersecting near the top of the viewport wins.
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible[0]) setActive(visible[0].target.id);
      },
      { rootMargin: "-96px 0px -60% 0px", threshold: 0 },
    );
    sections.forEach((el) => observer.observe(el));
    return () => observer.disconnect();
  }, [categories]);

  return (
    <nav
      aria-label="Categories"
      className="border-border bg-background/95 sticky top-[61px] z-30 border-b backdrop-blur-md"
    >
      <div className="mx-auto flex max-w-6xl gap-6 overflow-x-auto overscroll-x-contain px-4 py-2 max-lg:[mask-image:linear-gradient(to_right,black_calc(100%-36px),transparent)] sm:px-6 lg:px-8">
        {categories.map((category, i) => {
          const current = active === category.id;
          return (
            <a
              key={category.id}
              href={`#${category.id}`}
              aria-current={current ? "true" : undefined}
              className={`microcap inline-flex min-h-11 shrink-0 items-center transition-colors ${
                current ? "text-sage" : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <span aria-hidden="true" className="text-faint mr-2 font-mono">
                {String(i + 1).padStart(2, "0")}
              </span>
              {category.title}
            </a>
          );
        })}
      </div>
    </nav>
  );
}
