import { useState } from "react";
import { X } from "lucide-react";
import { fieldStyles } from "@/components/app";
import { SECRET_MAX_TAGS, TAG_PATTERN } from "@/types";

/**
 * TagInput - add tags with Enter or a comma, remove with × or Backspace
 *
 * Tags are normalized like the API does (trimmed, lowercased, unique) and
 * checked against its pattern before they're added.
 */
export function TagInput({
  id,
  value,
  onChange,
  disabled,
  suggestions = [],
}: {
  id: string;
  value: string[];
  onChange: (tags: string[]) => void;
  disabled?: boolean;
  /** Existing tags to offer while typing (most used first). */
  suggestions?: string[];
}) {
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);

  const commit = (raw: string) => {
    const tag = raw.trim().toLowerCase();
    if (!tag) return;
    if (!TAG_PATTERN.test(tag)) {
      setError("Tags use up to 32 letters, digits, '.', '_' or '-'.");
      return;
    }
    if (value.length >= SECRET_MAX_TAGS) {
      setError(`At most ${SECRET_MAX_TAGS} tags.`);
      return;
    }
    if (!value.includes(tag)) onChange([...value, tag]);
    setDraft("");
    setError(null);
  };

  const needle = draft.trim().toLowerCase();
  const matches = needle
    ? suggestions.filter((t) => t.includes(needle) && !value.includes(t)).slice(0, 6)
    : [];

  return (
    <div>
      <div
        className={`${fieldStyles} focus-within:border-brand focus-within:outline-focus-ring flex flex-wrap items-center gap-1.5 py-2 focus-within:outline-2`}
        aria-invalid={error ? true : undefined}
      >
        {value.map((tag) => (
          <span
            key={tag}
            className="border-border text-foreground inline-flex items-center gap-1 rounded-sm border py-0.5 pr-0 pl-2 text-sm tabular-nums"
          >
            {tag}
            <button
              type="button"
              aria-label={`Remove tag ${tag}`}
              disabled={disabled}
              onClick={() => onChange(value.filter((t) => t !== tag))}
              className="text-faint hover:text-foreground -my-1 flex size-7 items-center justify-center"
            >
              <X size={11} strokeWidth={2} aria-hidden="true" />
            </button>
          </span>
        ))}
        <input
          id={id}
          value={draft}
          disabled={disabled}
          placeholder={value.length === 0 ? "billing, prod-eu…" : ""}
          onChange={(event) => {
            const next = event.target.value;
            if (next.endsWith(",")) commit(next.slice(0, -1));
            else setDraft(next);
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              commit(draft);
            } else if (event.key === "Backspace" && draft === "" && value.length > 0) {
              onChange(value.slice(0, -1));
            }
          }}
          onBlur={() => commit(draft)}
          className="placeholder:text-faint min-w-24 flex-1 bg-transparent py-0.5 focus:outline-none"
        />
      </div>
      {matches.length > 0 && (
        <div className="mt-1.5 flex flex-wrap items-center gap-1.5" aria-label="Tag suggestions">
          <span className="microcap">Existing</span>
          {matches.map((tag) => (
            <button
              key={tag}
              type="button"
              // Keep focus in the input so blur doesn't commit the draft first.
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => commit(tag)}
              className="border-border text-muted-foreground hover:border-border hover:text-foreground rounded-sm border px-1.5 py-0.5 text-xs tabular-nums transition-colors"
            >
              {tag}
            </button>
          ))}
        </div>
      )}
      {error && (
        <p role="alert" className="text-error mt-1.5 text-sm tabular-nums">
          {error}
        </p>
      )}
    </div>
  );
}
