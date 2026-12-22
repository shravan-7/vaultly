# Performance baseline

What one instance does with 20,000 secrets, and how to measure it again (Slice 11.4).

```sh
make load-test
```

It starts a Compose stack from the checkout and fills one workspace: 20 vaults of 1,000 secrets, and 50 members who can open half of them each. Then it loads the stack with [k6](https://k6.io), three times:

- **Steady:** 5 sign-ins, 50 listings, 25 searches and 25 reveals a second, together for 30 seconds. The latencies are from here.
- **Alone:** each operation by itself for 8 seconds, from 16 clients that don't pause. This gives the most a second.

Every answer is checked, and one wrong answer fails the test. Rate limits are raised out of the way.

## Reference numbers

22 December 2026, on a laptop: Intel Core i5-12500H (16 threads), 16 GB of memory, NVMe SSD, Docker 29.10 on Linux. The stack and k6 share it, so a server that does nothing else should do better. Each cell is the range of three runs.

| | p50 | p95 | Most a second, alone |
| --- | --- | --- | --- |
| Sign-in | 32 ms | 155–578 ms | 106–121 |
| Listing a vault (first page) | 7 ms | 42–109 ms | 1,433–1,558 |
| Search across vaults | 19 ms | 79–235 ms | 449–482 |
| Reveal (decrypts, and writes an audit entry) | 6 ms | 24–87 ms | 2,506–2,778 |

About 121,000 answers were checked, and all were right.

**Compare the medians and throughput, not the p95.** The first two repeat from run to run. The tail doesn't: on the same code, other runs had a p95 from 36 ms to 2 s for sign-in. The cause isn't established. In one run the disk's flush time went from 0.8 to 10 ms half way through, at the same rate of writes, so the laptop's SSD is one suspect.

Sign-in is slow on purpose: it hashes the password with Argon2id. That takes processor time and 19 MiB each, so processors limit sign-ins, and nothing else here comes close to them.

## What it found

Two slow queries, both fixed. Before, with the same load:

| | p50 before | p50 after | Alone, before | Alone, after |
| --- | --- | --- | --- | --- |
| Search | 165–214 ms | 19 ms | 43–47/s | 449–482/s |
| Listing | 13–14 ms | 7 ms | 794–886/s | 1,433–1,558/s |
| Reveal | 10–17 ms | 6 ms | 1,031–1,125/s | 2,506–2,778/s |

1. **Search** checked whether the person may open the vault for each secret that matched. It now checks each vault once. The dashboard, the tags, the expiring secrets and the workspace list had the same pattern.
2. **Every request in a workspace** counted its secrets, because loading the workspace did. The counts are now read only where they're shown.

## What costs most now

- **Search**, about 26 ms of Postgres's time each under this load. A term that matches thousands of secrets costs most: all of them are ranked to show the best 50. Terms under three characters can't use the index.
- **Listing**, about 5 ms: it counts all the vault's secrets to show the total.

Both grow with the number of secrets. Neither needs work at this size.
