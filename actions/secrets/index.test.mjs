// Unit tests for the Vaultly secrets action: node --test actions/secrets.
// Its run against a live API is apps/api/tests/integration/action_test.go.

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

import {
  assetName,
  cli,
  load,
  escapeData,
  fileEntry,
  input,
  installCli,
  maskCommands,
  parseSecrets,
  parseVaults,
  wantedVersion,
} from "./index.mjs";

test("inputs are read as the runner passes them", () => {
  const env = { "INPUT_EXPORT-ENV": " false ", INPUT_SERVER: "https://v.example" };
  assert.equal(input("export-env", env), "false");
  assert.equal(input("server", env), "https://v.example");
  assert.equal(input("missing", env), "");
});

test("secrets: NAME=VAULT/SECRET/FIELD, the label may hold slashes", () => {
  assert.deepEqual(
    parseSecrets("DB_PASSWORD=Production/Prod DB/password\n\n# a comment\n  KEY = CI/stripe/live/key  "),
    [
      { name: "DB_PASSWORD", vault: "Production", secret: "Prod DB", field: "password" },
      { name: "KEY", vault: "CI", secret: "stripe/live", field: "key" },
    ],
  );
  for (const bad of [
    "NOEQUALS",
    "1X=a/b/c",
    "X=a/b",
    "X=/b/c",
    "X=a//c",
    "X=a/b/",
    "X=a",
    "X=--allow-unsafe-env/b/c",
  ]) {
    assert.throws(() => parseSecrets(bad), /NAME=VAULT\/SECRET\/FIELD/, bad);
  }
  assert.deepEqual(parseVaults("Production\n  Staging \n#x\n"), ["Production", "Staging"]);
  assert.throws(() => parseVaults("--allow-unsafe-env"), /can't start with "-"/);
});

test("masks: the value and each of its lines, escaped", () => {
  assert.deepEqual(maskCommands("p%ss"), ["::add-mask::p%25ss"]);
  assert.deepEqual(maskCommands("-----BEGIN-----\nabc\n-----END-----\n"), [
    "::add-mask::-----BEGIN-----%0Aabc%0A-----END-----",
    "::add-mask::-----BEGIN-----",
    "::add-mask::abc",
    "::add-mask::-----END-----",
  ]);
  assert.deepEqual(maskCommands("  \n"), []);
  assert.equal(escapeData("a\r\nb%"), "a%0D%0Ab%25");
});

test("file entries use a delimiter the value can't end early", () => {
  const value = "line1\nghadelimiter_x\nEOF";
  const entry = fileEntry("KEY", value);
  const [head, ...rest] = entry.split("\n");
  const delimiter = head.slice("KEY<<".length);
  assert.match(delimiter, /^ghadelimiter_[0-9a-f-]{36}$/);
  assert.equal(rest.join("\n"), `${value}\n${delimiter}\n`);
});

test("the CLI version follows the action's tag", () => {
  assert.equal(wantedVersion("v1.2.3", {}), "1.2.3");
  assert.equal(wantedVersion("", { GITHUB_ACTION_REF: "v0.3.0" }), "0.3.0");
  assert.equal(wantedVersion("", { GITHUB_ACTION_REF: "main" }), "latest");
  assert.equal(wantedVersion("", {}), "latest");
  assert.equal(wantedVersion("", { GITHUB_ACTION_REF: "v1" }), "latest");
  assert.equal(wantedVersion("latest", {}), "latest");
  assert.throws(() => wantedVersion("../../x", {}), /cli-version/);
  assert.equal(assetName("0.3.0", "linux", "x64"), "vaultly_0.3.0_linux_amd64.tar.gz");
  assert.equal(assetName("0.3.0", "win32", "arm64"), "vaultly_0.3.0_windows_arm64.zip");
  assert.throws(() => assetName("0.3.0", "aix", "x64"), /no vaultly CLI build/);
});

/** A fake releases site serving one release, with checksums as given. */
async function fakeReleases(t, { tamper = false } = {}) {
  const dir = mkdtempSync(join(tmpdir(), "vaultly-release-"));
  const asset = assetName("9.9.9");
  const stem = asset.replace(/\.(tar\.gz|zip)$/, "");
  const exe = asset.endsWith(".zip") ? "vaultly.exe" : "vaultly";
  mkdirSync(join(dir, stem));
  writeFileSync(join(dir, stem, exe), "#!/bin/sh\necho fake vaultly\n");
  const archive = join(dir, asset);
  execFileSync(
    "tar",
    asset.endsWith(".zip") ? ["-a", "-cf", archive, "-C", dir, stem] : ["-czf", archive, "-C", dir, stem],
  );
  const bytes = readFileSync(archive);
  const sum = createHash("sha256")
    .update(tamper ? Buffer.from("other") : bytes)
    .digest("hex");
  const files = {
    [`/download/v9.9.9/${asset}`]: bytes,
    "/download/v9.9.9/checksums.txt": Buffer.from(`${sum}  ${asset}\n${"0".repeat(64)}  vaultly_9.9.9_other.zip\n`),
  };
  const server = createServer((req, res) => {
    if (req.url === "/latest") {
      res.writeHead(302, { location: "https://example.invalid/owner/vaultly/releases/tag/v9.9.9" }).end();
      return;
    }
    const body = files[req.url];
    res.writeHead(body ? 200 : 404).end(body);
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => server.close());
  return { base: `http://127.0.0.1:${server.address().port}`, dir };
}

test("installs the release's CLI after checking its checksum", async (t) => {
  const { base } = await fakeReleases(t);
  const bin = await installCli("latest", base, mkdtempSync(join(tmpdir(), "vaultly-install-")));
  assert.match(bin, /vaultly(\.exe)?$/);
  if (process.platform !== "win32") {
    assert.equal(execFileSync(bin).toString(), "fake vaultly\n");
  }
});

test("refuses an archive that doesn't match the checksums", async (t) => {
  const { base } = await fakeReleases(t, { tamper: true });
  await assert.rejects(installCli("9.9.9", base, mkdtempSync(join(tmpdir(), "vaultly-install-"))), /doesn't match/);
  await assert.rejects(installCli("1.0.0", base, mkdtempSync(join(tmpdir(), "vaultly-install-"))), /HTTP 404/);
});

test("the CLI's output never reaches an error", { skip: process.platform === "win32" }, async () => {
  const dir = mkdtempSync(join(tmpdir(), "vaultly-cli-"));
  const fake = (name, body) => {
    const file = join(dir, name);
    writeFileSync(file, `#!/bin/sh\n${body}\n`);
    chmodSync(file, 0o755);
    return file;
  };
  const notJSON = fake("not-json", "echo 'hunter2-not-json'");
  const err = await cli(notJSON, ["get"], {}).catch((e) => e);
  assert.match(err.message, /isn't JSON/);
  assert.doesNotMatch(err.message, /hunter2/);

  const said = fake("refused", "echo 'hunter2-out'; echo 'vaultly: not allowed' >&2; exit 1");
  assert.equal((await cli(said, ["get"], {}).catch((e) => e)).message, "not allowed");

  const silent = fake("silent", "echo 'hunter2-out'; exit 3");
  const quiet = await cli(silent, ["env"], {}).catch((e) => e);
  assert.equal(quiet.message, "vaultly env failed (3)");
});

test(
  "the CLI gets neither the action's inputs nor names it can't set",
  { skip: process.platform === "win32" },
  async () => {
    const dir = mkdtempSync(join(tmpdir(), "vaultly-load-"));
    const bin = join(dir, "vaultly");
    // env answers with whether it saw INPUT_TOKEN and what VAULTLY_TOKEN was.
    writeFileSync(
      bin,
      `#!/bin/sh\nif [ "$2" = Bad ]; then echo '{"A-B":"x"}'; exit; fi\nprintf '{"SAW_INPUT":"%s","TOKEN":"%s"}\\n' "\${INPUT_TOKEN:-no}" "$VAULTLY_TOKEN"\n`,
    );
    chmodSync(bin, 0o755);
    const masked = [];
    const opts = { bin, server: "http://x", token: "vlt_t", secrets: [], allowUnsafe: false };
    const values = await load({ ...opts, vaults: ["Good"] }, { PATH: process.env.PATH, INPUT_TOKEN: "vlt_t" }, (v) =>
      masked.push(v),
    );
    assert.deepEqual(Object.fromEntries(values), { SAW_INPUT: "no", TOKEN: "vlt_t" });
    assert.deepEqual(masked, ["no", "vlt_t"]);
    await assert.rejects(load({ ...opts, vaults: ["Bad"] }, { PATH: process.env.PATH }), /can't set/);
  },
);
