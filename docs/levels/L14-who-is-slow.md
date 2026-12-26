# L14 · Who Is Slow?

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 18 "Seeing What Your Application Is Doing" and chapter 22 "Monitoring MongoDB"<br>
> 🎯 Quests: [L14-1](../quests/L14-1.md) 🟢 · [L14-2](../quests/L14-2.md) 🔵 · [L14-3](../quests/L14-3.md) 🗺️ · [L14-4](../quests/L14-4.md) 🧠 · [L14-5](../quests/L14-5.md) 🗺️<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

You are on call. The studio has a script that raises the alarm when the database is busy. It rings every Friday night, and everybody has learned to turn over and sleep on. On Tuesday the shop was slow for three hours, and it did not ring at all.

## Core ideas

### 1. Three places to look

| Place | Shows | Good for |
|---|---|---|
| `$currentOp` | what is running now, and sessions that hold something | operations that hang |
| the profiler and the slow query log | operations that took longer than a limit, with their plan | finding the query to repair |
| `serverStatus()`, `rs.status()` | counters and states of the whole server | watching all the time |

Counters only go up. One reading says little; the difference between two readings is a speed.

### 2. Causes, not volume

```
                          Friday night     missing index
operations per second     ▇▇▇▇▇▇▇▇         ▇▇
collection scans          –                ▇▇▇▇▇▇▇▇
```

How much is going on depends on the players. **How the server deals with it** depends on you. A good alarm looks at numbers that are close to zero when all is well, whether ten people play or ten thousand. Then the limit is easy to choose, and does not have to grow with the game.

### 3. Where each problem shows

- **A missing index** makes the server read whole collections. The server counts them: `metrics.queryExecutor.collectionScans`.
- **A forgotten transaction** does nothing at all, so it is in no list of slow operations. It holds what it has changed (L8), and the server has to keep old versions of the data for it. `$currentOp` shows such sessions if you ask for the idle ones too.
- **A secondary that falls behind** looks fine from the outside and answers every query, with old data (L7). `rs.status()` tells for each member when its last operation was made.

### 4. Who watches the watchman?

A script that runs on the server is silent when the server is gone. And it knows only this moment: whether 300 connections are many depends on yesterday.

```
mongod ──▶ exporter ──▶ Prometheus ──▶ rules ──▶ alert manager ──▶ a person
           numbers      history        "for       groups, waits,
                                       5 minutes" repeats
```

### 5. What runs out first

An incident is a number that jumps. Capacity is a number that creeps, and no alarm rings for it until the day it is too late.

| What | How much there is | How to see it creep |
|---|---|---|
| **Cache** | `cacheSizeGB` | pages **read into** the cache. If the data that is used every day fits, hardly any. If it does not, the number grows with every query |
| **Disk** | the volume | `dataSize`, `indexSize`, and the free space, once a week |
| **Connections** | `maxIncomingConnections` | the peak of the week (L21) |
| **Oplog window** | its size | hours, on the busiest day (L19) |

The data that is used every day, with the indexes for it, is the **working set**. It is much smaller than the database if people play this week's matches, and as large as the database if a report reads everything every night. It should fit into the cache. When it stops fitting, nothing breaks: reads go to the disk, one after the other, and everything gets ten times slower within a few weeks of growth.

## Quests

### 🟢 L14-1 Watch it work

Write **L14-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
db.noise.drop()
db.noise.insertMany([...Array(50000).keys()].map(i => ({ n: i, text: "x".repeat(100) })))

// Keep every operation of this database that takes more than 5 ms
db.setProfilingLevel(1, { slowms: 5 })
scans = () => db.serverStatus().metrics.queryExecutor.collectionScans.total
before = scans()
db.noise.find({ n: 4711 }).toArray()
scans() - before

db.system.profile.find({ ns: "studio.noise" }).sort({ ts: -1 }).limit(1).
  map(p => ({ ms: p.millis, plan: p.planSummary, read: p.docsExamined, returned: p.nreturned }))
db.setProfilingLevel(0, { slowms: 100 })   // slowms is for the whole server, and for its log, too

// In shell 1: an operation that takes long enough to be caught. In the end,
// read the error: who stopped it, maxTimeMS or you?
db.noise.find({ $where: "sleep(1) || true" }).maxTimeMS(20000).toArray().length

// In shell 2, while it runs: find it, and end it with db.killOp(<opid>)
db.getSiblingDB("admin").aggregate([{ $currentOp: {} }, { $match: { ns: "studio.noise" } }]).
  map(o => ({ opid: o.opid, seconds: o.secs_running, plan: o.planSummary }))

// In shell 1
db.noise.drop()
```

Write what you saw under **L14-1 Observation**, then run `quest check L14-1`.

### 🗺️ L14-5 Will it last until summer?

Use one of Act 6's simulated machines for this, so that it disturbs nobody:

```bash
make fleet
machine new 9.0
mongosh "mongodb://localhost:30017/studio?directConnection=true"
```

Make its cache small (lab only: at work leave this setting alone), and fill a collection beyond it. Then compare a small working set with a large one:

```javascript
db.adminCommand({ setParameter: 1, wiredTigerEngineRuntimeConfig: "cache_size=64M" }).ok
noise = () => require("crypto").randomBytes(6000).toString("base64")
fill = () => { for (let i = 0; i < 20; i++) db.matches.insertMany([...Array(1000).keys()].map(k => ({ _id: i * 1000 + k, replay: noise() }))) }
fill()

cache = () => { const c = db.serverStatus().wiredTiger.cache; return { usedMB: Math.round(c["bytes currently in the cache"] / 1e6), maxMB: Math.round(c["maximum bytes configured"] / 1e6), readMB: Math.round(c["bytes read into cache"] / 1e6) } }
visit = (n, among) => { const before = cache().readMB; for (let i = 0; i < n; i++) db.matches.findOne({ _id: Math.floor(Math.random() * among) }); return "MB read into the cache: " + (cache().readMB - before) }

visit(3000, 2000)       // everybody looks at this week's matches ...
visit(3000, 2000)       // ... and again
visit(3000, 20000)      // somebody looks at all of them ...
visit(3000, 20000)      // ... and again
cache()

s = db.stats(1024 * 1024); ({ dataMB: s.dataSize, onDiskMB: s.storageSize, indexMB: s.indexSize, diskUsedMB: Math.round(s.fsUsedSize), diskMB: Math.round(s.fsTotalSize) })
```

## What changed since the book

- **Query shapes** (8.0): the profiler and the slow query log give every query a `queryShapeHash`. A thousand searches for a thousand names have the same one, so you can count them as one query.
- **Query settings** (`setQuerySettings`, 8.0) let you give a query shape an index, or reject it, without changing the program. That is a quick way out during an incident.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Watch what the players feel**: how long a request takes, and how many fail. Alarm on that first, and use causes like the ones here to find out why.
- **Let the server refuse**: `maxTimeMS` on every query, and `notablescan` in a test system, keep problems out instead of reporting them.
- **A hosted monitoring service** is less work than your own Prometheus, and one more place that knows your data.

## Official documentation

- [$currentOp](https://www.mongodb.com/docs/manual/reference/operator/aggregation/currentOp/)
- [Database profiler](https://www.mongodb.com/docs/manual/tutorial/manage-the-database-profiler/)
- [serverStatus](https://www.mongodb.com/docs/manual/reference/command/serverStatus/)
