import { PageActions } from "./page-actions";

/**
 * PageHeader - the standard page opening
 *
 * Title, one description line, and the page's buttons (PageActions). Every
 * app page opens with this so headers stay consistent without each page
 * re-deciding spacing.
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
        <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance">{title}</h1>
        {description && (
          <p className="text-muted-foreground mt-1.5 max-w-[60ch] text-[14px] leading-relaxed">
            {description}
          </p>
        )}
      </div>
      {actions && <PageActions>{actions}</PageActions>}
    </div>
  );
}
