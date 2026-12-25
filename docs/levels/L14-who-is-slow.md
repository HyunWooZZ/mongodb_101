# L14 · Who Is Slow?

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 18 "Seeing What Your Application Is Doing" and chapter 22 "Monitoring MongoDB"<br>
> 🎯 Quests: L14-1 🟢 · L14-2 🔵 · L14-3 🗺️ · L14-4 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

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

db.system.profile.find({ ns: "studio.noise" }).sort({ ts: -1 }).limit(1)
  .map(p => ({ ms: p.millis, plan: p.planSummary, read: p.docsExamined, returned: p.nreturned }))
db.setProfilingLevel(0)

// An operation that takes long enough to be caught. Run it in one shell ...
db.noise.find({ $where: "sleep(1) || true" }).maxTimeMS(20000).toArray().length
// ... and look for it from another one, then end it with db.killOp(<opid>).
// (If you do not, maxTimeMS ends it.)
db.getSiblingDB("admin").aggregate([{ $currentOp: {} }, { $match: { ns: "studio.noise" } }])
  .map(o => ({ opid: o.opid, seconds: o.secs_running, plan: o.planSummary }))
db.noise.drop()
```

Write what you saw under **L14-1 Observation**, then run `quest check L14-1`.

## What changed since the book

- **Query shapes** (8.0): the profiler and the slow query log give every query a `queryShapeHash`. A thousand searches for a thousand names have the same one, so you can count them as one query.
- **Query settings** (`setQuerySettings`, 8.0) let you give a query shape an index, or reject it, without changing the program. That is a quick way out during an incident.

## Why this way? / Other options

- **Watch what the players feel**: how long a request takes, and how many fail. Alarm on that first, and use causes like the ones here to find out why.
- **Let the server refuse**: `maxTimeMS` on every query, and `notablescan` in a test system, keep problems out instead of reporting them.
- **A hosted monitoring service** is less work than your own Prometheus, and one more place that knows your data.

## Official documentation

- [$currentOp](https://www.mongodb.com/docs/manual/reference/operator/aggregation/currentOp/)
- [Database profiler](https://www.mongodb.com/docs/manual/tutorial/manage-the-database-profiler/)
- [serverStatus](https://www.mongodb.com/docs/manual/reference/command/serverStatus/)
