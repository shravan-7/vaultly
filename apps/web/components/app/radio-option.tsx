import type { ReactNode } from "react";

/**
 * RadioOption - one choice of a group, drawn as a card or a chip
 *
 * A real radio input laid over its drawing: the arrow keys move between
 * the options of one `name`, and Tab goes past the group.
 */
export function RadioOption({
  name,
  checked,
  onSelect,
  label,
  disabled,
  className = "",
  children,
}: {
  /** Shared by the group, unique on the page (useId). */
  name: string;
  checked: boolean;
  onSelect: () => void;
  /** For an option whose drawing has no text. */
  label?: string;
  disabled?: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <label
      title={label}
      className={`has-focus-visible:outline-brand relative has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-disabled:opacity-50 ${className}`}
    >
      <input
        type="radio"
        name={name}
        checked={checked}
        onChange={onSelect}
        disabled={disabled}
        aria-label={label}
        className="absolute inset-0 m-0 size-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
      />
      {children}
    </label>
  );
}
