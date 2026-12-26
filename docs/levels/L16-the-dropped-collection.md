# L16 · The Dropped Collection

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 23 "Making Backups"<br>
> 🎯 Quests: [L16-1](../quests/L16-1.md) 🟢 · [L16-2](../quests/L16-2.md) 🔵 · [L16-3](../quests/L16-3.md) 🗺️ · [L16-4](../quests/L16-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

17:42. A script was meant to correct one price and set the amount of every purchase to 0. Its author saw it, panicked, and dropped the collection to "start clean". The shop has not noticed: it keeps selling, into a new, empty collection. There is a dump from last night.

## Core ideas

### 1. A dump is a photograph

`mongodump` reads all documents and writes them to files. What happened afterwards is not in it, and with one dump per night that can be a whole day.

It is a photograph with a long exposure. While it reads, the game goes on, so a document that is read first is older than one that is read last. Two documents that belong together may not fit. `mongodump --oplog` also writes down what changed meanwhile, and `mongorestore --oplogReplay` makes one moment out of it. That works only for a dump of the whole server, not with `--db` or `--collection`, and not for a sharded cluster. This level's dump is without it. The oplog of the running replica set does the same for you, as you will see.

A replica set does not help here. The drop reached all members within milliseconds.

### 2. The oplog is the film

Every write since a while ago is in the oplog, in its order and with its time (L6): the good ones, the mistake, and what came after it.

![A timeline of the oplog from the dump at 03:00 to the mistake at 17:42 and beyond, with three restores: only the dump, all of the oplog, and what is wanted.](../figures/l16-film.svg)

1. The dump is made at 03:00. After that, every write is in the oplog.
2. At 17:42 somebody sets all amounts to 0, and a minute later drops the collection. The shop goes on selling.
3. Only the dump: a whole day of purchases is missing.
4. The dump and all of the oplog: the mistake happens a second time.
5. Wanted: everything up to just before the mistake, and the purchases that came after it.

The oplog has a fixed size and forgets its oldest entries. It is a film of the last hours or days, not of everything. If it no longer reaches back to the dump, the part in between is lost, and **nothing tells you so**: the restore runs through, and its result is wrong. Compare the oldest entry with the time of the dump first.

### 3. Dump and oplog together

Start from the photograph and play the film until just before the accident: that gives you the database at any moment since the dump. This is a **point-in-time restore**.

`mongorestore --oplogReplay` plays a file of oplog entries, and `--oplogLimit <seconds>:<number>` stops it before the given time. Entries describe results ("amount is now 250") and not steps ("add 50"), so playing one twice does no harm.

Look closely at what you select from the oplog. A single insert is an entry of its collection. Several inserts in one command, and everything in a transaction, can be packed into **one** `applyOps` entry with the namespace `admin.$cmd`. A filter on the collection's name does not find those. The shop of this level writes one purchase at a time. In your own system, check first, or replay the whole oplog on the second server and take from there what you need.

The time of an oplog entry is a pair: seconds since 1970, and a number that counts the entries within that second.

### 4. Repair beside the patient

Never try a restore for the first time on the running database.

![Two repairs. A restore over the running database puts everything back to 03:00; a restore on a second server lets you look first and copy back only what was damaged.](../figures/l16-beside.svg)

1. Over the running database, everything is as it was at 03:00, also what was fine.
2. On a second `mongod`, you restore the dump and play the oplog.
3. You look at the result, and start again if it is wrong.
4. You copy back only what was damaged. All else has moved on since and stays as it is.

On a second server you can look at the result, and start again if it is wrong. Then copy back only what was damaged. Everything else has moved on since the dump, and putting it back would be the next accident.

### 5. Two numbers to agree on

- **RPO** (recovery point objective): how much data may we lose? It decides how often you make backups, or whether you copy the oplog all the time.
- **RTO** (recovery time objective): how long may the repair take? It decides which kind of backup you need.

The people who own the data decide on them, not the ones who run the database. And only a restore that somebody has tried tells you the real numbers.

## Quests

### 🟢 L16-1 Find the moment

Write **L16-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
db.treasure.insertMany([{ _id: 1, gold: 10 }, { _id: 2, gold: 20 }])
db.treasure.updateOne({ _id: 1 }, { $inc: { gold: 5 } })
db.treasure.updateMany({}, { $set: { gold: 0 } })        // the mistake
db.treasure.drop()                                       // the panic

oplog = db.getSiblingDB("local").oplog.rs
oplog.find({ ns: "studio.treasure" }).sort({ $natural: -1 }).limit(5).map(e => ({ ts: e.ts, op: e.op, o: e.o }))
oplog.find({ ns: "studio.$cmd", "o.drop": "treasure" }).map(e => ({ ts: e.ts, o: e.o }))

// How far back does the film go?
rs.printReplicationInfo()
```

What did `$inc` become in the oplog, and where are the two inserts? (Look for `admin.$cmd`.) Write what you saw under **L16-1 Observation**, then run `quest check L16-1`.

## What changed since the book

- **A minimum time for the oplog** (4.4): `oplogMinRetentionHours` keeps entries for at least that long, even if the oplog grows beyond its size.
- **Packed oplog entries**: newer versions write several inserts of one command as a single `applyOps` entry. Scripts from the time of the book may overlook them.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Snapshots of the disk** take seconds, also for terabytes, and are quick to put back. You get everything as it was, not one collection.
- **A delayed secondary** (`secondaryDelaySecs`, always hidden and with priority 0) is an hour behind on purpose. For an hour after a mistake it still has the data, ready to be copied.
- **Copying the oplog continuously** to another place makes a restore possible to any second, also after the oplog has moved on. Tools such as Percona Backup for MongoDB and the managed services do it.
- **Rights** (L15) would have made this story impossible: the shop's user may not drop anything.

## Official documentation

- [Backup methods](https://www.mongodb.com/docs/manual/core/backups/)
- [mongorestore](https://www.mongodb.com/docs/database-tools/mongorestore/)
- [Oplog](https://www.mongodb.com/docs/manual/core/replica-set-oplog/)
