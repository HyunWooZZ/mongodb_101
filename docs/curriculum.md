# Level map

> How levels are built and graded: [Design](design.md). Chapters are from *MongoDB: The Definitive Guide*, 3rd ed.<br>
> **Must fail** lists the wrong answers CI plays against each level. A level without them is not built.

Status: ✅ playable and verified in CI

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
| ✅ L14 Who Is Slow? | 18, 22 | Profiler, `currentOp`, server metrics, alerts, capacity | Incidents missed, false alarms | An alarm on the number of operations; looking only at what runs now |
| ✅ L15 Keys to the Studio | 19 | Users, roles, least privilege, views | Access that should be denied, access that should work | `readWriteAnyDatabase` for everyone; built-in roles only; a view that hides one field and shows the next |
| ✅ L16 The Dropped Collection | 23 | Backups, the oplog, point-in-time recovery | Purchases lost or wrong after the restore, players damaged by it | Restoring only the last dump; replaying the whole oplog, the accident included |

## Act 6 · On call for the cluster

Five simulated machines, which your scripts stop, wipe, upgrade, and set up while a shop sells.

| Level | Book | You learn | Graded by | Must fail |
|---|---|---|---|---|
| ✅ L18 Nobody Notices | 13, 24 | Rolling maintenance and upgrades, clean stops, feature compatibility version | Longest pause of the shop, elections, versions, whether there is a way back | Not waiting; waiting for a time instead of a state; the primary first; raising the feature compatibility version on the same day |
| ✅ L19 Too Late to Catch Up | 11, 13 | Oplog window, members that are too stale, initial sync | Members that have not caught up, hours that any member may be away | Restarting it; repairing it without a larger oplog; a larger oplog on the primary only |
| ✅ L20 Two of Three Are Gone | 10, 11, 13 | Configuration and votes, forced reconfiguration, new members, arbiters | Time until the first payment, healthy voters, payments lost | An ordinary reconfiguration; stopping at one member; new members with a vote before they have data; lost members kept in the configuration; a new, empty replica set |
| ✅ L21 The Narrow Door | 21, 24 | Connection pools, Little's law, the configuration file, the machine below | Connections at the peak, connections opened, points of the studio's list | A client for every request; the default pool in every instance; a pool of one; a server that listens everywhere, or without a login |
| ✅ L22 Somebody Is Listening | 19, 24 | TLS modes, certificates, encryption on the disk | Machines that still take plain text after a power cut, unchecked certificates, longest pause | Only TLS in one step; stopping at `preferTLS`; a mode that is not in the file; accepting any certificate |

## Final raid

✅ **L17 The Raid**: your own code from L2, L6, L8, and L11, under more traffic and combined failures. No new starter code.
