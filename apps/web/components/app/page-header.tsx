/**
 * PageHeader - the standard page opening
 *
 * Title, one description line, and the page's buttons. Every app page opens
 * with this so headers stay consistent without each page re-deciding spacing.
 */

interface PageHeaderProps {
  title: string;
  description?: string | undefined;
  actions?: React.ReactNode;
}

export function PageHeader({ title, description, actions }: PageHeaderProps) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-5">
      <div className="max-w-full min-w-0">
        <h1 className="break-words">{title}</h1>
        {description && (
          <p className="text-muted-foreground mt-2.5 max-w-[60ch] text-lg leading-snug">
            {description}
          </p>
        )}
      </div>
      {actions && <div className="flex max-w-full flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}
