// The Vaultly secrets action (Slice 8.3, ADR-067): loads secrets into a
// GitHub Actions job through the vaultly CLI, masked before anything else
// sees them. No dependencies: the runner's Node and its file commands
// (GITHUB_ENV, GITHUB_OUTPUT) are all it needs.

import { execFile } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import { appendFileSync, chmodSync, existsSync, mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const run$ = promisify(execFile);

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

/** An input as the runner passes it: INPUT_<NAME>, spaces as underscores. */
export function input(name, env = process.env) {
  return (env[`INPUT_${name.replace(/ /g, "_").toUpperCase()}`] ?? "").trim();
}

/** Lines of a multi-line input, without blanks and # comments. */
function lines(text) {
  return text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l !== "" && !l.startsWith("#"));
}

/**
 * Parses the secrets input: NAME=VAULT/SECRET/FIELD per line. The vault is
 * up to the first slash and the field after the last, so a secret's label
 * may contain slashes; a vault's name and a field's can't.
 */
export function parseSecrets(text) {
  return lines(text).map((line, i) => {
    const eq = line.indexOf("=");
    const name = line.slice(0, eq).trim();
    const ref = line.slice(eq + 1).trim();
    const first = ref.indexOf("/");
    const last = ref.lastIndexOf("/");
    const vault = ref.slice(0, first);
    const secret = ref.slice(first + 1, last);
    const field = ref.slice(last + 1);
    if (eq < 0 || !NAME.test(name) || first < 0 || first === last || !vault || !secret || !field) {
      throw new Error(`secrets, line ${i + 1}: expected NAME=VAULT/SECRET/FIELD, got "${line}"`);
    }
    return { name, vault, secret, field };
  });
}

/** Parses the vaults input: one name per line. */
export function parseVaults(text) {
  return lines(text);
}

/** Escapes a workflow command's data (% \r \n), as the runner decodes it. */
export function escapeData(s) {
  return s.replace(/%/g, "%25").replace(/\r/g, "%0D").replace(/\n/g, "%0A");
}

/**
 * The ::add-mask:: commands for a value. The runner masks line by line, so
 * a multi-line value (a key) is masked one line at a time; the whole value
 * too, so it's hidden however it's printed.
 */
export function maskCommands(value) {
  const parts = new Set([value, ...value.split(/\r?\n/)].map((p) => p.trim()).filter((p) => p !== ""));
  return [...parts].map((p) => `::add-mask::${escapeData(p)}`);
}

/**
 * A NAME=value entry for a file command (GITHUB_ENV, GITHUB_OUTPUT), in the
 * multi-line form with a delimiter the value can't contain.
 */
export function fileEntry(name, value) {
  let delimiter;
  do {
    delimiter = `ghadelimiter_${randomUUID()}`;
  } while (value.includes(delimiter));
  return `${name}<<${delimiter}\n${value}\n${delimiter}\n`;
}

/** The release asset name for this runner. */
export function assetName(version, platform = process.platform, arch = process.arch) {
  const os = { linux: "linux", darwin: "darwin", win32: "windows" }[platform];
  const cpu = { x64: "amd64", arm64: "arm64" }[arch];
  if (!os || !cpu) throw new Error(`no vaultly CLI build for ${platform}/${arch}`);
  return `vaultly_${version}_${os}_${cpu}${os === "windows" ? ".zip" : ".tar.gz"}`;
}

/**
 * The CLI version to use: the input, else the action's own version when
 * it's used at a release tag (owner/vaultly/actions/secrets@v0.3.0), else
 * the latest release.
 */
export function wantedVersion(requested, env = process.env) {
  const v = requested.replace(/^v/, "");
  if (v) return v;
  const ref = env.GITHUB_ACTION_REF ?? "";
  const m = /^v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)$/.exec(ref);
  return m ? m[1] : "latest";
}

async function get(url) {
  const res = await fetch(url, { redirect: "follow" });
  if (!res.ok) throw new Error(`downloading ${url}: HTTP ${res.status}`);
  return Buffer.from(await res.arrayBuffer());
}

/**
 * Downloads the CLI from a release, checks it against the release's
 * checksums.txt and unpacks it; returns the binary's path. base is the
 * releases URL (https://github.com/<owner>/<repo>/releases).
 */
export async function installCli(
  version,
  base,
  dir = mkdtempSync(join(process.env.RUNNER_TEMP || tmpdir(), "vaultly-")),
) {
  if (version === "latest") {
    // /releases/latest redirects to /releases/tag/vX.Y.Z.
    const res = await fetch(`${base}/latest`, { redirect: "manual" });
    const m = /\/tag\/v?([^/]+)$/.exec(res.headers.get("location") ?? "");
    if (!m) throw new Error(`couldn't find the latest vaultly release at ${base}`);
    version = m[1];
  }
  const asset = assetName(version);
  const download = `${base}/download/v${version}`;
  let archive, sums;
  try {
    [archive, sums] = await Promise.all([get(`${download}/${asset}`), get(`${download}/checksums.txt`)]);
  } catch (err) {
    throw new Error(`${err.message}: does release v${version} have the CLI? It ships from 0.3.0; set cli-version`, {
      cause: err,
    });
  }
  const want = sums
    .toString("utf8")
    .split("\n")
    .map((l) => l.trim().split(/\s+/))
    .find(([, file]) => file === asset)?.[0];
  const got = createHash("sha256").update(archive).digest("hex");
  if (!want || want !== got) {
    throw new Error(`${asset} doesn't match the release's checksums.txt (want ${want ?? "none"}, got ${got})`);
  }
  mkdirSync(dir, { recursive: true });
  const file = join(dir, asset);
  writeFileSync(file, archive);
  // Windows' own tar (bsdtar) reads the .zip; Git's GNU tar, which may come
  // first on a runner's PATH, can't.
  const tar =
    process.platform === "win32" ? join(process.env.SystemRoot || "C:\\Windows", "System32", "tar.exe") : "tar";
  await run$(tar, ["-xf", file, "-C", dir]);
  const stem = asset.replace(/\.(tar\.gz|zip)$/, "");
  const bin = join(dir, stem, asset.endsWith(".zip") ? "vaultly.exe" : "vaultly");
  if (!existsSync(bin)) throw new Error(`${asset} has no vaultly binary`);
  chmodSync(bin, 0o755);
  return bin;
}

/** Runs the CLI with --json and parses its answer; its error is thrown in its words. */
async function cli(bin, args, env) {
  try {
    const { stdout } = await run$(bin, [...args, "--json"], { env, maxBuffer: 64 << 20 });
    return JSON.parse(stdout);
  } catch (err) {
    const said = (err.stderr ?? "")
      .toString()
      .trim()
      .replace(/^vaultly: /, "");
    throw new Error(said || err.message);
  }
}

/** Reads every requested secret: a map of name to value. */
export async function load({ bin, server, token, secrets, vaults, allowUnsafe }, baseEnv = process.env) {
  // The token goes to the CLI in its environment, never its arguments.
  const env = { ...baseEnv, VAULTLY_SERVER: server, VAULTLY_TOKEN: token, VAULTLY_NO_KEYRING: "1" };
  const values = new Map();
  const from = new Map();
  const add = (name, value, source) => {
    if (name === "names") throw new Error(`${source} gives "names", which is this action's own output`);
    if (from.has(name)) throw new Error(`${from.get(name)} and ${source} both give ${name}`);
    values.set(name, value);
    from.set(name, source);
  };
  for (const v of vaults) {
    const vars = await cli(bin, ["env", v, ...(allowUnsafe ? ["--allow-unsafe-env"] : [])], env);
    for (const [name, value] of Object.entries(vars)) add(name, value, `vault ${v}`);
  }
  for (const s of secrets) {
    const { value } = await cli(bin, ["get", `${s.vault}/${s.secret}`, s.field], env);
    if (typeof value !== "string") throw new Error(`${s.vault}/${s.secret} has no field ${s.field}`);
    add(s.name, value, `${s.vault}/${s.secret}/${s.field}`);
  }
  return values;
}

/** The action. out writes workflow commands (stdout). */
export async function main(env = process.env, out = (line) => process.stdout.write(`${line}\n`)) {
  const server = input("server", env);
  const token = input("token", env);
  if (token) out(`::add-mask::${escapeData(token)}`);
  if (!server) throw new Error("server is required");
  if (!token) throw new Error("token is required: a service account token, from the repository's secrets");
  const secrets = parseSecrets(input("secrets", env));
  const vaults = parseVaults(input("vaults", env));
  if (secrets.length === 0 && vaults.length === 0) throw new Error("nothing to load: set secrets, vaults or both");

  const releases =
    env.VAULTLY_ACTION_RELEASES ?? `https://github.com/${env.GITHUB_ACTION_REPOSITORY || "shravan-7/vaultly"}/releases`;
  const bin = input("cli-path", env) || (await installCli(wantedVersion(input("cli-version", env), env), releases));
  const values = await load(
    { bin, server, token, secrets, vaults, allowUnsafe: input("allow-unsafe-env", env) === "true" },
    env,
  );

  // Masked first, so no later line can show a value.
  for (const value of values.values()) for (const cmd of maskCommands(value)) out(cmd);
  const exportEnv = input("export-env", env) !== "false";
  for (const [name, value] of values) {
    appendFileSync(env.GITHUB_OUTPUT, fileEntry(name, value));
    if (exportEnv) appendFileSync(env.GITHUB_ENV, fileEntry(name, value));
  }
  appendFileSync(env.GITHUB_OUTPUT, fileEntry("names", [...values.keys()].join(",")));
  out(`Loaded ${values.size} secret${values.size === 1 ? "" : "s"}: ${[...values.keys()].join(", ")}`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((err) => {
    process.stdout.write(`::error::${escapeData(err.message)}\n`);
    process.exitCode = 1;
  });
}
