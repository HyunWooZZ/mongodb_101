# L12 · A Million Heartbeats

> 📖 Time series collections are newer than the book. Read [Time series](https://www.mongodb.com/docs/manual/core/timeseries-collections/) instead.<br>
> 🎯 Quests: [L12-1](../quests/L12-1.md) 🟢 · [L12-2](../quests/L12-2.md) 🔵 · [L12-3](../quests/L12-3.md) 🔵 · [L12-4](../quests/L12-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

A hundred game servers report every 30 seconds how they are doing. That is almost ten million heartbeats a month, each one a document, and the disk is full. Last week a server was silent for half an hour, and the graph showed nothing unusual.

## Core ideas

### 1. Measurements are different

Measurements arrive in the order of time, are never changed, and are read in ranges. Neighbours are almost the same:

```
as documents                                             as columns
{ at: 01:00:00, server: {s007, asia}, players: 61 }      server   s007, asia          once
{ at: 01:00:30, server: {s007, asia}, players: 61 }      at       01:00:00  +30 +30 +30
{ at: 01:01:00, server: {s007, asia}, players: 62 }      players  61  +0 +1 +0
{ at: 01:01:30, server: {s007, asia}, players: 62 }
```

A **time series collection** does the right-hand side for you. It groups the measurements of one source and a stretch of time into a **bucket**, stores every field as a compressed column, and still shows you single documents. This is the bucket pattern of L4, built in.

### 2. Time field and meta field

| | What goes there | Example |
|---|---|---|
| `timeField` | when it was measured | `at` |
| `metaField` | who measured it: names the source, never changes | `server` |
| all others | what was measured | `players`, `cpu` |

Measurements share a bucket only if their meta fields are **equal**. That makes the meta field the most important choice:

- Without one, all sources are mixed in the same buckets.
- With something in it that is always different, every measurement gets a bucket of its own.

`granularity` tells the server how far apart the measurements of one source are, so that a bucket covers a sensible stretch of time. `expireAfterSeconds` lets the collection delete what is too old, whole buckets at a time.

### 3. What a query reads

A query reads buckets, and opens those that may contain a match. The server creates an index on the meta field and the time. It is an index on the meta field **as a whole**. If the meta field is an object and a query names only one field in it, that index does not lead to the right buckets.

You can add indexes on fields inside the meta field, together with the time.

### 4. Time without data

![A timeline of heartbeats with a gap in the middle. Grouping gives windows only before and after the gap; the wanted result has windows with zero in it.](../figures/l12-gap.svg)

1. The server is off and sends nothing.
2. `$group` makes a window for what is there. The gap leaves no trace.
3. Wanted: a window for every step, with a zero where nothing came.

Grouping counts what is there. What is **not** there leaves no trace, and in monitoring that is often the message. Two stages deal with it: `$densify` adds documents for the missing steps of a sequence, and `$fill` gives fields without a value one, such as the last known value.

## Quests

### 🟢 L12-1 Look inside a bucket

Write **L12-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
beats = [...Array(20000).keys()].map(i => ({
  at: new Date(Date.UTC(2026, 10, 1) + Math.floor(i / 10) * 30000), server: "s" + i % 10, players: 50 + i % 7 }))

db.plain.drop(); db.series.drop()
db.createCollection("series", { timeseries: { timeField: "at", metaField: "server" } })
db.plain.insertMany(beats); db.series.insertMany(beats)

["plain", "series"].map(n => [n, (db[n].stats().size / beats.length).toFixed(1) + " bytes per heartbeat"])
db.series.stats().timeseries.bucketCount

// How a query is answered: look for the number of buckets it opened
plan = db.series.find({ server: "s7", at: { $gte: new Date(Date.UTC(2026, 10, 1, 2)), $lt: new Date(Date.UTC(2026, 10, 1, 3)) } }).
  explain("executionStats"); plan.stages.map(s => Object.keys(s)[0])
// The first stage reads buckets, the next one unpacks them
read = plan.stages[0].$cursor.executionStats; ({ buckets: read.totalDocsExamined, heartbeats: 120 })

db.plain.drop(); db.series.drop()
```

Write what you saw under **L12-1 Observation**, then run `quest check L12-1`.

## What changed since the book

Everything in this level: **time series collections** came with MongoDB 5.0, `$dateTrunc` with 5.0, `$densify` with 5.1, and `$fill` with 5.3. Before, you built buckets by hand.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **A monitoring system** such as Prometheus is made for exactly this, with alerts on top. Keep heartbeats in the database if you want to ask about them together with the game's data.
- **Keep less.** One value per ten minutes is enough for last month's graph. Write it into a collection of its own (`$merge`), and let the raw data expire after a few days.
- **Plain documents with a TTL index** are fine for small amounts, or if you have to change single measurements.

## Official documentation

- [Create and query a time series collection](https://www.mongodb.com/docs/manual/core/timeseries/timeseries-procedures/)
- [Best practices for time series](https://www.mongodb.com/docs/manual/core/timeseries/timeseries-best-practices/)
- [$densify](https://www.mongodb.com/docs/manual/reference/operator/aggregation/densify/) and [$fill](https://www.mongodb.com/docs/manual/reference/operator/aggregation/fill/)
