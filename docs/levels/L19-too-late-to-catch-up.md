# L19 · Too Late to Catch Up

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 11 "Components of a Replica Set" (syncing) and chapter 13 "Administration" (resizing the oplog)<br>
> 🎯 Quests: [L19-1](../quests/L19-1.md) 🟢 · [L19-2](../quests/L19-2.md) 🔵 · [L19-3](../quests/L19-3.md) 🗺️ · [L19-4](../quests/L19-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

On Friday evening somebody pulled the wrong cable. The shop did not notice: two of three machines were enough. On Monday morning the cable is back, machine 2 is on, and everybody expects it to catch up. An hour later it still says `RECOVERING`.

## Core ideas

### 1. The oplog forgets

A secondary copies the oplog of another member (L6). The oplog has a fixed size: when it is full, the oldest entries go. So it covers a stretch of **time**, and how long that is depends on how much is written.

```
quiet Sunday     ├──────────────── 100 hours ────────────────┤
Friday night                                     ├─ 9 hours ─┤
                 the same number of megabytes
```

This stretch is the **oplog window**. `rs.printReplicationInfo()` shows it for the member you ask.

### 2. Too stale

![Two members come back. One needs an entry that the oplog of machine 0 still has; the other needs one that is gone and stays in RECOVERING.](../figures/l19-stale.svg)

1. Machine 2 was away for a short time. What it needs next is still in the oplog of machine 0.
2. It was away for longer than the oplog reaches. What it needs next is gone.
3. It cannot skip the gap, so it stays in `RECOVERING`. A restart changes nothing.

Machine 2 knows exactly what it needs next, and asks every other member for it. If nobody has it any more, there is no way to catch up. Skipping the gap would give a member that looks healthy and is wrong, so it stays in `RECOVERING` and serves nobody. Restarting it changes nothing: what it needs is still gone.

`RECOVERING` alone does not prove that. A member is in this state for a moment after many a restart, and leaves it by itself. The proof is in two times: the last operation that machine 2 has applied, and the oldest entry in the oplogs of the others.

### 3. Starting from nothing

A member with an empty data directory makes an **initial sync**: it copies all collections from another member, builds the indexes, and then applies everything that was written in the meantime. The replica set does this by itself as soon as the member starts.

Before you delete a data directory, be sure whose it is, that this member really cannot catch up, and that the others are healthy: from now on they hold the only good copies. If there is room, move the directory aside instead, and delete it when all is well.

An initial sync reads everything from its source, and the shop feels that. The new member also collects the oplog entries that arrive while it copies, and needs disk space for them. Until it is done you have two copies, not three. By default it copies from the primary. `initialSyncSourceReadPreference: secondary` at its start spares the one that the shop needs most.

The manual goes one step further: take the member out of the configuration, let it copy with `votes: 0`, and give the vote back when it has caught up. Then it does not count for any majority while it is empty. In a set of three the majority is two either way, so the short way does here. In a larger set, or if more than one member is ill, take the long one. And `SECONDARY` at the end is not enough: look at the lag, too.

### 4. How large is large enough?

Work it out from the time, not from the disk:

> megabytes per hour in the **busiest** hour × hours that a machine may be away = size

- Any member may be the one that has to help. **Every** member needs the size.
- `replSetResizeOplog` changes it while mongod runs, on the member that you ask and on no other. The least it accepts is 990 MB. It wants the size as a `Double`.
- `replication.oplogSizeMB` in the file is used once, when a member makes its oplog. It does nothing for an oplog that exists, and everything for a member that starts from nothing.
- `storage.oplogMinRetentionHours` promises a time instead of a size. The oplog then grows as far as it has to, and fills the disk if nobody watches.

By default a member takes 5% of the free disk, at least 990 MB and at most 50 GB. Whether that is much or little, only your write load can say.

### 5. When starting from nothing takes too long

For a large database an initial sync takes many hours or days. All that time one member less can fail, another one works for two, and a longer break in the connection may mean that everything starts again.

The other way is to bring the data by other means: a snapshot of the disk of a healthy member, with the database `local` in it, because that is where the oplog lives. The new member then only has to catch up from the moment of the snapshot, and that moment must be within the oplog window. Files that are copied from a running mongod without a snapshot are no copy, and neither is a `mongodump`.

## Quests

### 🟢 L19-1 How long do we remember?

Write **L19-1 Prediction** first. Then make a replica set with a tiny oplog:

```bash
make fleet
OPLOG_MB=8 machine new 9.0
mongosh "mongodb://localhost:30017,localhost:30018,localhost:30019/studio?replicaSet=fleet"
```

```javascript
rs.printReplicationInfo()
fill = n => { for (let i = 0; i < n; i++) db.events.insertMany([...Array(100).keys()].map(k => ({ k, text: "x".repeat(10000) }))) }
fill(3)
rs.printReplicationInfo()     // the last event moves on

fill(20); sleep(3000); fill(5); sleep(3000)
rs.printReplicationInfo()     // and now the first one, too
rs.printSecondaryReplicationInfo()

// One member at a time. This one is the primary.
db.adminCommand({ replSetResizeOplog: 1, size: Double(2000) })
rs.printReplicationInfo()
new Mongo("mongodb://localhost:30018/?directConnection=true").getDB("local").oplog.rs.stats().maxSize / 1024 / 1024
```

Write what you saw under **L19-1 Observation**, then run `quest check L19-1`.

## What changed since the book

- **`oplogMinRetentionHours`** (4.4): a promise in hours instead of megabytes.
- **Initial sync by copying files** (5.2) is quicker than reading every document, and part of the Enterprise edition.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **A generous oplog** costs disk and nothing else. It decides how long a machine may be away, how long a change stream may pause (L11), and how old the last dump may be for a point-in-time restore (L16).
- **An alarm on the window**: watch the hours that the oplog covers, and wake somebody while a missing member can still catch up.
- **More members** give the shop a reserve while one of them starts from nothing.
- **Hosted services** replace a member from a snapshot. The arithmetic is the same.

## Official documentation

- [Replica set oplog](https://www.mongodb.com/docs/manual/core/replica-set-oplog/)
- [Resync a member](https://www.mongodb.com/docs/manual/tutorial/resync-replica-set-member/)
- [replSetResizeOplog](https://www.mongodb.com/docs/manual/reference/command/replSetResizeOplog/)
