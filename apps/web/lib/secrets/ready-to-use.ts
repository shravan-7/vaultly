/**
 * A secret's fields put together the way the next program wants them: an
 * address to connect to, a command to run, a file to save. Each gives null when
 * the fields don't say enough to be sure.
 */

type Fields = Record<string, string | undefined>;

/** The address to open in a browser, or null when it isn't a web address. */
export function websiteHref(raw: string | undefined): string | null {
  const text = raw?.trim() ?? "";
  if (/\s/.test(text)) return null;
  const address = /^[a-z][a-z0-9+.-]*:\/\//i.test(text)
    ? text
    : /^[a-z0-9-]+(\.[a-z0-9-]+)+(:\d+)?([/?#]|$)/i.test(text)
      ? `https://${text}`
      : "";
  try {
    const url = new URL(address);
    return url.protocol === "https:" || url.protocol === "http:" ? url.href : null;
  } catch {
    return null;
  }
}

/** What a database is spoken to in, by its usual port. */
const SCHEMES: Record<string, { scheme: string; ssl?: string }> = {
  "5432": { scheme: "postgresql", ssl: "sslmode" },
  "6432": { scheme: "postgresql", ssl: "sslmode" },
  "3306": { scheme: "mysql", ssl: "ssl-mode" },
  "27017": { scheme: "mongodb" },
  "6379": { scheme: "redis" },
};
/** Words only PostgreSQL uses, for when no port is given. */
const POSTGRES_SSL = ["disable", "allow", "prefer", "require", "verify-ca", "verify-full"];

function hostAndPort(fields: Fields): { host: string; port: string } | null {
  const raw = fields.host?.trim() ?? "";
  const given = fields.port?.trim() ?? "";
  if (given && !/^\d{1,5}$/.test(given)) return null;
  const named = /^([a-z0-9._-]+)(?::(\d{1,5}))?$/i.exec(raw);
  if (named) return { host: named[1] as string, port: given || (named[2] ?? "") };
  const v6 = /^\[?([0-9a-f:]*:[0-9a-f:.]*)\]?$/i.exec(raw);
  return v6 ? { host: `[${v6[1]}]`, port: given } : null;
}

/**
 * One line to connect to a database with. Null when its kind can't be told, or
 * when the line couldn't say how the connection is to be encrypted.
 */
export function connectionString(fields: Fields, password: string): string | null {
  const at = hostAndPort(fields);
  if (!at) return null;
  const sslMode = fields.sslMode?.trim() ?? "";
  const kind =
    SCHEMES[at.port] ??
    (!at.port && POSTGRES_SSL.includes(sslMode.toLowerCase()) ? SCHEMES["5432"] : undefined);
  if (!kind || (sslMode && !kind.ssl)) return null;
  const user = encodeURIComponent(fields.username?.trim() ?? "");
  const database = encodeURIComponent(fields.database?.trim() ?? "");
  return (
    `${kind.scheme}://${user}:${encodeURIComponent(password)}@${at.host}` +
    (at.port && `:${at.port}`) +
    (database && `/${database}`) +
    (sslMode && `${database ? "" : "/"}?${kind.ssl}=${encodeURIComponent(sslMode)}`)
  );
}

/**
 * The command that opens a host. It's pasted into a shell, and whoever edits
 * the secret wrote its parts, so only plain names get in.
 */
export function sshCommand(fields: Fields): string | null {
  const host = /^([a-z0-9][a-z0-9._-]*)(?::(\d{1,5}))?$/i.exec(fields.host?.trim() ?? "");
  const user = fields.username?.trim() ?? "";
  if (!host || (user && !/^[a-z0-9_][a-z0-9._-]*$/i.test(user))) return null;
  return `ssh ${host[2] ? `-p ${host[2]} ` : ""}${user && `${user}@`}${host[1]}`;
}

/** A file name from a secret's name. */
export function fileName(label: string, extension: string): string {
  const name = label
    .toLowerCase()
    .replace(new RegExp(`\\.${extension}$`), "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `${name || "secret"}.${extension}`;
}

/** A private key as ssh reads it: Unix line endings, and one at the end. */
export function keyFile(key: string): string {
  return `${key.replace(/\r\n?/g, "\n").trimEnd()}\n`;
}
