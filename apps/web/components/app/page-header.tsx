/**
 * PageHeader - the standard page opening
 *
 * Title, one description line, and an actions slot on the right where
 * page-level controls (a create button, a filter) will sit once real
 * surfaces land. Every app page opens with this so headers stay
 * consistent without each page re-deciding spacing.
 */

interface PageHeaderProps {
  title: string;
  description?: string | undefined;
  actions?: React.ReactNode;
}

export function PageHeader({ title, description, actions }: PageHeaderProps) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-x-8 gap-y-3">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
          {title}
        </h1>
        {description && (
          <p className="text-muted-foreground mt-2.5 max-w-[52ch] text-[15px] leading-relaxed">
            {description}
          </p>
        )}
      </div>
      {actions && (
        <div className="flex max-w-full shrink-0 flex-wrap items-center gap-3">{actions}</div>
      )}
    </div>
  );
}
