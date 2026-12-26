# L7 · Yesterday's Balance

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 11 "Components of a Replica Set" and chapter 12 "Connecting to a Replica Set from Your Application"<br>
> 🎯 Quests: [L7-1](../quests/L7-1.md) 🟢 · [L7-2](../quests/L7-2.md) 🔵 · [L7-3](../quests/L7-3.md) 🗺️ · [L7-4](../quests/L7-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

To take work off the primary, somebody moved all reads to the secondaries. Most of the time nobody notices. But every evening a few players finish a match, open their wallet, and see the balance from before. They write to support, and when support looks, everything is fine.

## Core ideas

### 1. Secondaries are behind

A secondary copies the primary's oplog and applies it. Usually it is milliseconds behind. A backup, a slow disk, or a large index build can make it seconds or hours.

![A timeline of a player and three members. Two members have the new balance of 150 when the player reads from the third one, which still says 100.](../figures/l7-stale-read.svg)

1. The player earns 50, and the primary writes 150.
2. Member 1 has copied it. Two of three have the write, so it is confirmed.
3. The player asks for the balance, and the read goes to member 2. A backup holds it up.
4. Member 2 answers with what it has: 100.

`w: "majority"` was satisfied by the primary and member 1. The read went to member 2. Every part did its job, and the player saw an old balance.

### 2. Where a read goes

The **read preference** tells the driver which members may answer:

| Read preference | Goes to |
|---|---|
| `primary` (default) | the primary only |
| `primaryPreferred` | the primary, or a secondary if there is none |
| `secondary` | a secondary only |
| `secondaryPreferred` | a secondary, or the primary if there is none |
| `nearest` | any member with a short round trip |

If several members fit, the driver picks one of them at random. So two reads in a row can come from two members, and the second answer can be **older** than the first.

### 3. Causal consistency

Every operation has a time in the oplog, its **operation time**. A read can say: "answer only after you have applied everything up to this time". A member that is not there yet waits.

![Two reads from a member that is behind. Without a time it answers 100 at once; with the time of the last write it waits until it has applied it and answers 150.](../figures/l7-causal.svg)

1. A read without a time: the member answers with what it has.
2. The answer comes at once, and it is old.
3. The read says: only after operation #4, the player's last write.
4. The member waits until it has applied #4.
5. The answer comes a little later and is right.

A **causally consistent session** does this for you: the session remembers the time of its last operation and sends it with the next one. Your own writes are visible to your later reads, whichever member answers.

The full promise needs a majority on both sides: majority writes, which are the default, **and** read concern `majority`. With `local` reads the session waits just the same, but in a network partition it may be waiting for a member of the wrong side, whose data is thrown away later.

A session belongs to one program. If the next request arrives somewhere else, only the times it knows can be passed on:

| In the session | Means |
|---|---|
| operation time | up to here this client has seen |
| cluster time | the newest time that anyone in the cluster has told it |

### 4. Too old, or too new

The **read concern** says what kind of data a member may return:

| Read concern | Returns | Can be rolled back later | Can be old |
|---|---|---|---|
| `local` (default) | what this member has | yes | yes |
| `majority` | what this member knows a majority has | no | yes |
| `linearizable` (primary only) | every write that was confirmed before the read began | no | no, but slow, and without a majority it waits for ever: always set `maxTimeMS` |

`majority` answers "is this certain?", not "is this new?". Freshness comes from the primary, or from causal consistency.

## Quests

### 🟢 L7-1 A secondary that is behind

Write **L7-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
db.notes.insertOne({ _id: 1, text: "old" }, { writeConcern: { w: 3 } })

// A direct connection to one secondary. A secondary may copy from another
// one: take one that nobody copies from, so that only this one falls behind
members = rs.status().members
name = members.find(m => m.stateStr === "SECONDARY" && !members.some(o => o.syncSourceHost === m.name)).name
one = new Mongo(`mongodb://${name}/?directConnection=true&readPreference=secondaryPreferred`)

// Lock it, as a backup does. It goes on answering reads.
one.getDB("admin").runCommand({ fsync: 1, lock: true })
db.notes.updateOne({ _id: 1 }, { $set: { text: "new" } })
one.getDB("studio").notes.findOne()

// How far behind is each member?
rs.status().members.map(m => [m.name, m.stateStr, m.optimeDate])

// Unlock it again. Do not forget this one.
one.getDB("admin").runCommand({ fsyncUnlock: 1 })
one.getDB("studio").notes.findOne()
```

Write what you saw under **L7-1 Observation**, then run `quest check L7-1`.

### 🗺️ L7-3 Which read concern?

Read [Read concern](https://www.mongodb.com/docs/manual/reference/read-concern/) and [Read preference](https://www.mongodb.com/docs/manual/core/read-preference/). Then answer in `NOTES.md`.

## What changed since the book

- **`w: "majority"` is the default** since MongoDB 5.0, so the confirmation in this level already means two members. The book still had to ask for it.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Read from the primary** where being right matters and the load allows it. It is the default for good reasons.
- **Return the new balance with the write** (`findOneAndUpdate`), and show that one. Often the simplest answer, as long as nobody asks again.
- **`maxStalenessSeconds`** keeps reads away from members that are far behind, 90 seconds at least. It is a guard against broken members, not a promise to one player.
- **More secondaries do not make writes faster.** Every member applies every write. For more writes you need shards (L9).

## Official documentation

- [Causal consistency and read and write concerns](https://www.mongodb.com/docs/manual/core/causal-consistency-read-write-concerns/)
- [Read preference](https://www.mongodb.com/docs/manual/core/read-preference/)
- [Read concern](https://www.mongodb.com/docs/manual/reference/read-concern/)
