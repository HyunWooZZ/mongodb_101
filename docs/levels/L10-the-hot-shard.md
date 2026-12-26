# L10 · The Hot Shard

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 17 "Sharding Administration"<br>
> 🎯 Quests: [L10-1](../quests/L10-1.md) 🟢 · [L10-2](../quests/L10-2.md) 🔵 · [L10-3](../quests/L10-3.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

Guild events are sharded by guild, and for a year that was right: hundreds of small guilds, spread evenly. This season everybody joined the world guild. Now seven of ten events belong to it, one shard is at its limit, and the other one is bored.

## Core ideas

### 1. Why a shard gets hot

![Two shards with ranges of guilds. Shard A gets 3 of 20 events; shard B gets 17 of 20 because the very large guild is there.](../figures/l10-hot-shard.svg)

1. Shard A holds half of the guilds, and hardly any of the work.
2. Shard B holds the other half and the one guild that everybody is in. All its events have the same key and stay together.

A key can be right when you choose it and wrong a year later, because the data has changed. The usual sign is one busy shard next to idle ones, for writes, for reads, or for both.

### 2. What the balancer can do

The balancer moves ranges until the shards hold about the same amount of data. It has two limits:

- **It cannot divide one value.** All documents with the same shard key stay together. A range that has become too large and cannot be divided is called **jumbo**.
- **It looks at data, not at work.** Two shards with equal data can have very different numbers of writes.

### 3. Changing a shard key

| | Refine the key | Reshard the collection |
|---|---|---|
| New key | the old one with more fields at the end | any |
| Data | stays where it is; the balancer moves it later | is copied into a new collection |
| Free disk space | hardly any | for a second copy of the data and its indexes |
| Time | an instant, then hours of balancing | at least 5 minutes in production |
| Writes | go on | wait for up to 2 seconds at the end |

Both work while the collection is in use. What happens inside a resharding:

![A timeline of a resharding. The old copy takes writes while the new one is copied and catches up; a copy made by hand has no step in which it catches up.](../figures/l10-reshard.svg)

1. The new copy is made while the game goes on writing to the old one.
2. It catches up: it applies the writes that arrived meanwhile, from the oplog.
3. Writes wait for a moment, and the new copy takes over.
4. A copy that you make by hand has no second step. What was written while it ran is missing.

The important part is the middle one: the new copy reads the writes that arrived while it was made. A copy that you make by hand has no such step.

## Quests

### 🟢 L10-1 Find the hot shard

Write **L10-1 Prediction** first. Run `quest check L10-2` once with the script as you got it. Then:

```bash
mongosh "mongodb://localhost:28017/studio"
```

```javascript
// A small copy of the problem
db.demo.drop()
sh.shardCollection("studio.demo", { guildId: 1 })
db.demo.insertMany([...Array(20000).keys()].map(i => (
  { guildId: i % 10 < 7 ? "guild-world" : "guild-" + i % 300, playerId: "p" + i % 5000, note: "x".repeat(200) })))

// What does each shard hold?
hold = ns => db.getSiblingDB("admin").aggregate([{ $shardedDataDistribution: {} }, { $match: { ns } }]).
  toArray()[0].shards.map(s => ({ shard: s.shardName, documents: s.numOwnedDocuments }))
hold("studio.demo")

// Which ranges are there? Wait half a minute, and look again.
db.getSiblingDB("config").chunks.find({ uuid: db.getSiblingDB("config").collections.findOne({ _id: "studio.demo" }).uuid }).
  map(c => ({ from: c.min.guildId, to: c.max.guildId, shard: c.shard, jumbo: c.jumbo }))
db.demo.drop()
```

Write what you saw under **L10-1 Observation**, then run `quest check L10-1`.

## What changed since the book

- **Refining a shard key** came with MongoDB 4.4, **resharding** with 5.0. The book's advice for a bad key was to dump the data and load it again.
- **Faster resharding** (8.0): the data is read in its natural order and the indexes are built at the end. Resharding to the **same** key (`forceRedistribution`) is now a quick way to spread data over new shards.

The lab lifts the minimum of five minutes, so your resharding takes seconds.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Choose the second field from your queries.** `playerId` divides the guild and is known to the queries of this level. A random suffix would divide it as well, and no query would know it.
- **Zones** pin ranges to shards: give the world guild a shard of its own. That makes room for the others, but not for the guild.
- **Take work away from the database.** Does every chat message have to be stored on its own? Buckets (L4) turn many writes into few.
- **Copying by hand** can work if your program writes to both collections during the move, and somebody proves that nothing is missing. That is what resharding does for you.

## Official documentation

- [Change a shard key](https://www.mongodb.com/docs/manual/core/sharding-change-a-shard-key/)
- [Reshard a collection](https://www.mongodb.com/docs/manual/core/sharding-reshard-a-collection/)
- [Refine a shard key](https://www.mongodb.com/docs/manual/core/sharding-refine-a-shard-key/)
