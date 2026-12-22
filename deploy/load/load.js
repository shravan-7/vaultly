// The load test's requests (load-test.sh, Slice 11.4). First all four at a
// steady rate together, for latency; then each alone, as fast as 16 clients
// can, for throughput.
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

const data = JSON.parse(open("/work/data.json"));
const base = `${data.url}/api/v1`;
const json = { "Content-Type": "application/json" };
const steady = 30; // seconds
const burst = 8;
const names = ["sign-in", "listing", "search", "reveal"];

const at = (rate, fn) => ({
  executor: "constant-arrival-rate", exec: fn, rate, timeUnit: "1s", duration: `${steady}s`,
  preAllocatedVUs: 20, maxVUs: 200, tags: { phase: "steady" },
});
const alone = (i, fn) => ({
  executor: "constant-vus", exec: fn, vus: 16, duration: `${burst}s`, gracefulStop: "2s",
  startTime: `${steady + 3 + i * (burst + 3)}s`, tags: { phase: "burst" },
});

const thresholds = { checks: ["rate==1"] };
for (const op of names) {
  for (const phase of ["steady", "burst"]) {
    // Never fails: it makes k6 report the numbers by operation.
    thresholds[`http_req_duration{op:${op},phase:${phase}}`] = ["max>=0"];
    thresholds[`http_reqs{op:${op},phase:${phase}}`] = ["count>=0"];
  }
}

export const options = {
  insecureSkipTLSVerify: true,
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
  setupTimeout: "60s",
  thresholds,
  scenarios: {
    signin: at(5, "signIn"),
    listing: at(50, "listing"),
    search: at(25, "search"),
    reveal: at(25, "reveal"),
    signin_alone: alone(0, "signIn"),
    listing_alone: alone(1, "listing"),
    search_alone: alone(2, "search"),
    reveal_alone: alone(3, "reveal"),
  },
};

const pick = (list) => list[Math.floor(Math.random() * list.length)];
const post = (email, tags) =>
  http.post(`${base}/auth/login`, JSON.stringify({ email, password: data.password }), { headers: json, tags });

// Everyone signs in once, and the secrets to reveal are found.
export function setup() {
  return data.people.map((p) => {
    const token = post(p.email, { op: "setup" }).json("data.accessToken");
    if (!token) exec.test.abort(`${p.email} can't sign in`);
    const headers = { Authorization: `Bearer ${token}`, "X-Workspace-Id": data.workspace };
    const vault = pick(p.vaults);
    const res = http.get(`${base}/vaults/${vault}/secrets?perPage=50`, { headers, tags: { op: "setup" } });
    return { headers, vaults: p.vaults, vault, secrets: res.json("data").map((s) => [s.id, s.label]) };
  });
}

export function signIn() {
  const res = post(pick(data.people).email, { op: "sign-in" });
  check(res, { "signed in": (r) => r.status === 200 && !!r.json("data.accessToken") });
}

export function listing(people) {
  const p = pick(people);
  const res = http.get(`${base}/vaults/${pick(p.vaults)}/secrets`, { headers: p.headers, tags: { op: "listing" } });
  check(res, { listed: (r) => r.status === 200 && r.json("data").length > 0 });
}

export function search(people) {
  const p = pick(people);
  const q = pick(data.searches);
  const res = http.get(`${base}/secrets/search?search=${encodeURIComponent(q)}`, { headers: p.headers, tags: { op: "search" } });
  check(res, { searched: (r) => r.status === 200 && r.json("data").length > 0 });
}

// "Stripe production 7-00042" holds sk_7_42 (load-test.sh).
const keyOf = (label) => {
  const [vault, n] = label.split(" ")[2].split("-");
  return `sk_${vault}_${Number(n)}`;
};

export function reveal(people) {
  const p = pick(people);
  const [id, label] = pick(p.secrets);
  const url = `${base}/vaults/${p.vault}/secrets/${id}?reveal=true`;
  const res = http.get(url, { headers: p.headers, tags: { op: "reveal" } });
  check(res, { revealed: (r) => r.status === 200 && r.json("data.fields.key") === keyOf(label) });
}

export function handleSummary({ metrics }) {
  const lines = ["| | p50 | p95 | p99 | Alone, 16 clients |", "| --- | --- | --- | --- | --- |"];
  const ms = (n) => `${n < 10 ? n.toFixed(1) : Math.round(n)} ms`;
  for (const op of names) {
    const t = metrics[`http_req_duration{op:${op},phase:steady}`].values;
    const n = metrics[`http_reqs{op:${op},phase:burst}`].values.count / burst;
    lines.push(`| ${op} | ${ms(t.med)} | ${ms(t["p(95)"])} | ${ms(t["p(99)"])} | ${Math.round(n)}/s |`);
  }
  const { passes, fails } = metrics.checks.values;
  const dropped = metrics.dropped_iterations ? metrics.dropped_iterations.values.count : 0;
  lines.push("", `${passes} answers right, ${fails} wrong; ${dropped} requests not sent in time`, "");
  return { stdout: lines.join("\n") };
}
