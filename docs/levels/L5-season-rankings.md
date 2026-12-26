# L5 · Season Rankings

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 7 "Introduction to the Aggregation Framework"<br>
> 🎯 Quests: [L5-1](../quests/L5-1.md) 🟢 · [L5-2](../quests/L5-2.md) 🔵 · [L5-3](../quests/L5-3.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

Season 10 has begun. A script rebuilds the ranking every few minutes. It was right on the first day. Now players gain points while they sleep, and the script takes longer with every season the studio adds.

## Core ideas

### 1. A pipeline is a chain of stages

```
matches ──▶ $match ──▶ $unwind ──▶ $group ──▶ $setWindowFields ──▶ $out
            which      one per     one per    add the rank         write the
            matches    result      player                          result
```

Each stage takes the documents of the stage before it and hands on new ones.

| Stage | Hands on |
|---|---|
| `$match` | the documents that match, unchanged |
| `$unwind` | one document per element of an array |
| `$group` | one document per distinct key, with sums and counts |
| `$setWindowFields` | the same documents, with values that depend on their neighbours, such as a rank |

### 2. Filter first

The first stage reads the collection. If it is a `$match`, it can use an index, just like `find`. Later stages see only what earlier ones let through, so whatever you do not need should leave as early as possible.

![Two pipelines with the same stages. With the filter first, few documents reach the later stages; with the filter last, all of them pass every stage before it.](../figures/l5-pipeline.svg)

1. The filter comes first and can use an index. Few documents leave it.
2. Every later stage works only on those.
3. Without a filter at the start, every document is read and unwound, and all of them are grouped.
4. The filter throws most of the work away when it has been done.

The server moves a `$match` forward by itself where that cannot change the result. In MongoDB 9.0 that works even for a `$match` behind a `$group`, if it asks for the group's key. It cannot help when the filter asks for a value that the pipeline calculates first:

```
{ season: "s10" }                    the index knows where these matches are

{ $set: { n: <calculated> } }        n exists only after a match was read,
{ $match: { n: 10 } }                so all of them are read
```

Check with `explain`, not with hope.

### 3. What to do with the result

| Last stage | Rows that are in the result | Rows that are only in the target |
|---|---|---|
| `$out` | written | removed: the whole collection is replaced in one step |
| `$merge` | inserted, replaced, merged, or changed by a pipeline, as you say | stay as they are |

`$out` cannot write to a sharded collection. `$merge` can.

Ask of every script that runs again: what does it do to what the last run left behind?

## Quests

### 🟢 L5-1 A pipeline, stage by stage

Write **L5-1 Prediction** first. Run `quest check L5-2` once so that the matches exist. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
one = { $match: { _id: { $lt: 100 } } }
db.matches.aggregate([one, { $count: "documents" }])
db.matches.aggregate([one, { $unwind: "$results" }, { $count: "documents" }])
db.matches.aggregate([one, { $unwind: "$results" }, { $limit: 3 }])
db.matches.aggregate([one, { $unwind: "$results" },
  { $group: { _id: "$results.playerId", points: { $sum: "$results.points" } } },
  { $sort: { points: -1 } }, { $limit: 5 }])

// How many matches does a pipeline read?
db.matches.explain("executionStats").aggregate([{ $match: { season: "s10" } }, { $unwind: "$results" }]).
  stages?.[0].$cursor.executionStats.totalDocsExamined
```

Write what you saw under **L5-1 Observation**, then run `quest check L5-1`.

## What changed since the book

- **`$setWindowFields`** (5.0) calculates ranks, running totals, and moving averages. Before, a rank meant pushing everything into one array or counting in the application.
- **`$merge` and `$out`** can write into another database, and `$merge` (4.2) can write into the collection it reads.
- **A limit per operation**: since MongoDB 9.0 one query may use at most 1 GB or 20% of the server's memory, whichever is more. The limit of 100 MB per stage stays as it was; stages that need more write temporary files.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Update the ranking with every match.** It is always fresh, and reads nothing twice. But each match must count exactly once, and a cancelled match has to be taken back.
- **An on-demand view with `$merge`** fits when only a few rows change, for example one row per player and day. Then remove rows that are no longer in the source.
- **Calculate it when somebody looks.** Fine for a small guild. For the main ranking, every visitor would pay for the whole season.

## Official documentation

- [Aggregation pipeline optimization](https://www.mongodb.com/docs/manual/core/aggregation-pipeline-optimization/)
- [$out](https://www.mongodb.com/docs/manual/reference/operator/aggregation/out/) and [$merge](https://www.mongodb.com/docs/manual/reference/operator/aggregation/merge/)
- [$setWindowFields](https://www.mongodb.com/docs/manual/reference/operator/aggregation/setWindowFields/)
