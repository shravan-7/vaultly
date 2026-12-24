import { Database, FileCode2, KeyRound, LockKeyhole, NotebookPen, Terminal } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { SecretType } from "@/types";

/**
 * The secret types and their value fields, mirroring the API's schemas
 * (internal/service/secret.go). `sensitive` fields are masked until
 * revealed; `multiline` ones render as textareas.
 */
export interface SecretFieldSpec {
  name: string;
  label: string;
  required?: boolean;
  sensitive?: boolean;
  multiline?: boolean;
  placeholder?: string;
  /** The key one-time codes are made from: pages show the code instead. */
  oneTime?: boolean;
  hint?: string;
}

export interface SecretTypeSpec {
  type: SecretType;
  label: string;
  description: string;
  icon: LucideIcon;
  /** Example label for the form's placeholder. */
  example: string;
  fields: SecretFieldSpec[];
}

export const SECRET_TYPES: SecretTypeSpec[] = [
  {
    type: "password",
    example: "Admin console login",
    label: "Password",
    description: "A login: username, password and where it's used.",
    icon: LockKeyhole,
    fields: [
      { name: "username", label: "Username", placeholder: "admin" },
      { name: "password", label: "Password", required: true, sensitive: true },
      {
        name: "oneTimeKey",
        label: "One-time code key",
        sensitive: true,
        oneTime: true,
        placeholder: "JBSW Y3DP EHPK 3PXP",
        hint: "The key a site shows when you set up an authenticator app, or its otpauth:// address. The code then shows on this secret's page.",
      },
      { name: "url", label: "URL", placeholder: "https://example.com/login" },
      { name: "notes", label: "Notes", multiline: true },
    ],
  },
  {
    type: "api_key",
    example: "Stripe live key",
    label: "API key",
    description: "A key or token for a third-party service.",
    icon: KeyRound,
    fields: [
      { name: "service", label: "Service", placeholder: "Stripe" },
      { name: "key", label: "Key", required: true, sensitive: true, placeholder: "sk_live_…" },
      { name: "environment", label: "Environment", placeholder: "production" },
      { name: "notes", label: "Notes", multiline: true },
    ],
  },
  {
    type: "env_file",
    example: "Checkout service .env",
    label: "Environment file",
    description: "A whole .env file, kept as one value.",
    icon: FileCode2,
    fields: [
      { name: "environment", label: "Environment", placeholder: "staging" },
      {
        name: "content",
        label: "Content",
        required: true,
        sensitive: true,
        multiline: true,
        placeholder: "DATABASE_URL=postgres://…",
      },
    ],
  },
  {
    type: "ssh_key",
    example: "Bastion host",
    label: "SSH key",
    description: "A key pair, its passphrase and the host it opens.",
    icon: Terminal,
    fields: [
      {
        name: "privateKey",
        label: "Private key",
        required: true,
        sensitive: true,
        multiline: true,
        placeholder: "-----BEGIN OPENSSH PRIVATE KEY-----",
      },
      { name: "publicKey", label: "Public key", multiline: true, placeholder: "ssh-ed25519 AAAA…" },
      { name: "passphrase", label: "Passphrase", sensitive: true },
      { name: "host", label: "Host", placeholder: "10.0.0.1" },
      { name: "username", label: "Username", placeholder: "ubuntu" },
    ],
  },
  {
    type: "db_credential",
    example: "Orders database",
    label: "Database credential",
    description: "Everything needed to connect to a database.",
    icon: Database,
    fields: [
      { name: "host", label: "Host", required: true, placeholder: "db.example.com" },
      { name: "port", label: "Port", placeholder: "5432" },
      { name: "database", label: "Database", placeholder: "app" },
      { name: "username", label: "Username", placeholder: "app_user" },
      { name: "password", label: "Password", required: true, sensitive: true },
      { name: "sslMode", label: "SSL mode", placeholder: "require" },
      { name: "notes", label: "Notes", multiline: true },
    ],
  },
  {
    type: "secure_note",
    example: "Office safe",
    label: "Secure note",
    description: "Text to keep safe: a recovery plan, a combination, a procedure.",
    icon: NotebookPen,
    fields: [
      {
        name: "content",
        label: "Note",
        required: true,
        sensitive: true,
        multiline: true,
        placeholder: "Write anything that shouldn't sit in plain text.",
      },
    ],
  },
];

const BY_TYPE = Object.fromEntries(SECRET_TYPES.map((spec) => [spec.type, spec])) as Record<
  SecretType,
  SecretTypeSpec
>;

/** The value a secret is kept for: the password, the key, the file. */
export function mainField(spec: SecretTypeSpec): SecretFieldSpec {
  return (spec.fields.find((f) => f.required && f.sensitive) ?? spec.fields[0]) as SecretFieldSpec;
}

export function secretTypeSpec(type: SecretType): SecretTypeSpec {
  return BY_TYPE[type];
}
