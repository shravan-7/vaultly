/** Up to two letters for someone: of their name, or of their address without one. */
export function initialsFor(fullName: string, email: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  if (parts.length > 0) {
    return parts
      .slice(0, 2)
      .map((part) => Array.from(part)[0])
      .join("")
      .toUpperCase();
  }
  return (email[0] ?? "·").toUpperCase();
}
