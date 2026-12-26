# L9 · Splitting the Matches

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapters 14 to 16 on sharding and shard keys<br>
> 🎯 Quests: [L9-1](../quests/L9-1.md) 🟢 · [L9-2](../quests/L9-2.md) 🔵 · [L9-3](../quests/L9-3.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The game has more matches than one primary can write. Operations has set up a cluster with two shards, and somebody sharded the matches by the time they start. Now there are two servers. One of them does all the work.

## Core ideas

### 1. What a shard key does

```
        game
          │
       mongos ── knows which range of the key lives on which shard
        ╱   ╲
 shard A     shard B
 p0000 … p1999   p2000 … p3999        one collection, two halves
```

Every document has a value for the **shard key**: one or more of its fields. The collection is cut into ranges of that value, and every range lives on one shard. The **mongos** looks at the shard key in a write or a query and passes it on. The **balancer** moves ranges between shards until each has about the same amount of data.

**`_id` is no longer unique by itself.** Each shard looks only at its own documents. If the shard key is another field, two shards can hold the same `_id`, and no error tells you. The same is true for every unique index that does not begin with the shard key. Whoever relies on "a payment can exist only once" (L6, L8) has to shard by that ID, or keep the IDs in a collection of their own that is.

So the key decides two things for good: **where a new document goes**, and **what a query must know to find it**.

### 2. Three ways to choose badly

| Weakness | Example | What happens |
|---|---|---|
| It grows | a time, a counter, an ObjectId | every new document belongs to the last range, on one shard |
| Few values | region, mode, yes or no | there cannot be more ranges than values |
| One common value | the world guild, a bot | all its documents must stay together |

![Where new matches go with two shard keys. With the start time as key they all go to the shard with the last range; with the player as key each shard gets half.](../figures/l9-growing.svg)

1. With the start time as key, shard A has a stretch of the past. No new match belongs there.
2. Shard B has the last range, "from 18:00 to now". Every new match belongs there.
3. With the player as key, a new match can belong anywhere.
4. So both shards share the work.

### 3. Where a query goes

If a query contains the shard key, or its first fields, the mongos asks only the shard that has it: a **targeted** query. Otherwise it has to ask all of them and put the answers together: **scatter and gather**.

![A query with the shard key reaches one shard, the other stays idle. A query without it makes both shards work.](../figures/l9-targeted.svg)

1. The query names the player, which is the shard key. The mongos knows which shard has that range.
2. The query names only the region. Every shard has to look, and the mongos puts the answers together.

A scattered query is not wrong. But every shard works on every one of them, so adding shards does not make room for more. A nightly report may scatter. The page that players open most should not.

### 4. Ranges or hashes

| | `{ field: 1 }` | `{ field: "hashed" }` |
|---|---|---|
| Neighbouring values | stay together | are scattered |
| A range such as "from Monday to Friday" | few shards | all shards |
| One exact value | one shard | one shard |
| Values that grow | bad | fine |
| A collection that starts small | on one shard until the balancer has moved ranges | on all shards at once |

A key with two fields can combine the strengths: the first one spreads and is known to every query, the second one keeps things in order or divides values that are too common.

The shard key only says **where**. Inside the shard the query needs an index like anywhere else (L3): one for "the newest matches of this player" has the player first and the time second.

## Quests

### 🟢 L9-1 Ask before you shard

Write **L9-1 Prediction** first. Run `quest check L9-2` once so that the cluster runs and the matches exist. The cluster of this act has its own address, the mongos on port 28017:

```bash
mongosh "mongodb://localhost:28017/studio"
```

```javascript
sh.status()

// Give the server a candidate, and let it look at the data.
look = key => {
  db.matches.createIndex(key)
  const c = db.matches.analyzeShardKey(key, { readWriteDistribution: false }).keyCharacteristics
  return { values: c.numDistinctValues, mostCommon: c.mostCommonValues[0], growing: c.monotonicity.type }
}
look({ startedAt: 1 })
look({ region: 1 })
look({ playerId: 1 })

// Which shards does a query ask?
db.matches.find({ playerId: "p0000042" }).explain().queryPlanner.winningPlan.shards.map(s => s.shardName)
```

`monotonic` means that the values only grow. Write what you saw under **L9-1 Observation**, then run `quest check L9-1`.

## What changed since the book

- **`analyzeShardKey`** (7.0) checks a candidate against your data, and with `configureQueryAnalyzer` against your real queries too. The book could only tell you what to look for.
- **You can change your mind.** In 4.2 a shard key was for ever. Since then keys can be refined (4.4) and collections resharded (5.0). L10 does it.
- **The balancer compares the amount of data** since MongoDB 6.0. Before, it compared the number of chunks.
- **A config shard** (8.0): the servers that store the cluster's configuration can hold data as well. This lab uses it to save memory.
- **`moveCollection`** (8.0) moves a whole unsharded collection to another shard. Often that is all you need.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **A larger machine** is simpler than a cluster, until there is none, or until one machine is too much to lose.
- **Separate clusters by region** (or zones in one cluster) keep players' data near them, and in their country if the law asks for it.
- **Archive first.** Matches from last year may not need to be in the same collection, or the same database.

The lab uses chunks of 1 MB so that the balancer has something to do. The default is 128 MB. With as little data as here you would not shard at all.

## Official documentation

- [Choose a shard key](https://www.mongodb.com/docs/manual/core/sharding-choose-a-shard-key/)
- [analyzeShardKey](https://www.mongodb.com/docs/manual/reference/command/analyzeshardkey/)
- [Targeted operations and broadcast operations](https://www.mongodb.com/docs/manual/core/sharded-cluster-query-router/)
