# Level map

> How levels are built and graded: [Design](design.md). Chapters are from *MongoDB: The Definitive Guide*, 3rd ed.
> **Must fail** lists the wrong answers CI plays against each level. A level without them is not built.

Status: ⬜ planned · 🚧 in progress · ✅ playable and verified in CI

## Act 1 · Application developer

| Level | Book | You learn | Graded by | Must fail |
|---|---|---|---|---|
| ✅ L1 First Documents | 1–4 | Documents, BSON types, `_id`, ordered and unordered bulk writes | Missing players, wrong types | An ordered import that stops at the first duplicate; dates and money kept as strings |
| ✅ L2 The Limited Drop | 3 | Atomic updates, unique indexes, idempotent requests | Items oversold, players served twice, stock left while buyers were refused | Read, then write; an atomic decrement that a repeated request runs twice |
| ✅ L3 The Slow Lobby | 5–6 | Compound indexes, equality-sort-range, covered queries, the cost of an index | Documents examined per document returned, in-memory sorts, number of indexes | One index per field; range before sort; an index for every query |
| ✅ L4 The Endless Backpack | 9 | Embedding and referencing, unbounded arrays, schema versions | Largest document, documents read per screen, items lost while migrating | The growing array; one document per item; a migration that overwrites live changes |
| ✅ L5 Season Rankings | 7 | Aggregation, `$lookup`, `$merge`, memory limits | Wrong rows, documents examined, rows wrong after a second run | Filtering on a calculated value; adding to totals that a rerun counts again; leaving rows whose matches were cancelled |

## Act 2 · On call for the replica set

| Level | Book | You learn | Graded by | Must fail |
|---|---|---|---|---|
| ✅ L6 The Primary Is Gone | 10–13, 20 | Oplog, elections, rollback, write concern, retryable writes | Acknowledged payments lost, payments stored twice | `w: 1`; retrying by hand with a new `_id` |
| ✅ L7 Yesterday's Balance | 11–12 | Read preference, read concern, causal consistency | Stale reads, share of reads the primary serves | Secondary reads without a session; everything from the primary |
| ✅ L8 The Trade | 8 | Transactions, write conflicts, unknown commit results | Gems created or destroyed, trades refused without a reason | Two separate updates; a transaction without a retry; side effects inside the callback; no record of the trade |

## Act 3 · Outgrowing one replica set

| Level | Book | You learn | Graded by | Must fail |
|---|---|---|---|---|
| ✅ L9 Splitting the Matches | 14–16 | Shard keys: cardinality, frequency, monotonic keys, targeted queries | Share of queries sent to one shard, share of data on the largest shard | A growing key; a key with few values; a hashed `_id` that every query must scatter for |
| ✅ L10 The Hot Shard | 17 | Balancer, refining and resharding a live collection | Writes lost during the move, share of writes on the busiest shard | Copying the collection by hand while it takes writes; hashing the guild, which is still one value |

## Act 4 · Since the book

| Level | You learn | Graded by | Must fail |
|---|---|---|---|
| ✅ L11 Follow the Changes | Change streams, resume tokens, idempotent effects | Changes missed or applied twice after a crash | No resume token; saving the token before the effect, or after it |
| ✅ L12 A Million Heartbeats | Time series collections, granularity, expiry | Storage size, documents read, retention, wrong windows | One plain document per heartbeat; no meta field; no index inside it; a report without the silent windows |
| ✅ L13 Find My Friend | Full-text and vector search with `mongot` | Recall against exact answers, documents read | A regular expression; a filter after the vector search; comparing with every player |

## Act 5 · Platform owner

| Level | Book | You learn | Graded by | Must fail |
|---|---|---|---|---|
| ⬜ L14 Who Is Slow? | 18, 22 | Profiler, `currentOp`, server metrics, alerts | Incidents missed, false alarms | An alert on operation counts alone |
| ⬜ L15 Keys to the Studio | 19 | Users, roles, least privilege, views | Access that should be denied, access that should work | `readWriteAnyDatabase` for everyone |
| ⬜ L16 The Dropped Collection | 23 | Backups, the oplog, point-in-time recovery | Good writes missing after the restore, bad writes that came back | Restoring only the last dump; replaying the whole oplog, drop included |

## Final raid

⬜ **L17 The Raid**: your own code from L2, L6, L8, and L11, under more traffic and combined failures. No new starter code.

## Build order

L6 first: it needs the ledger, chaos, and the referee at once, so it proves the engine. Then act by act, one pull request each.
