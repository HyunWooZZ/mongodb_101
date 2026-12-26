# L6 · The Primary Is Gone

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapters 10 to 13 on replica sets, and chapter 20 "Durability"<br>
> 🎯 Quests: [L6-1](../quests/L6-1.md) 🟢 · [L6-2](../quests/L6-2.md) 🔵 · [L6-3](../quests/L6-3.md) 💀 · [L6-4](../quests/L6-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The shop writes every payment to MongoDB, and the game server hands out the item as soon as your service says "stored". Last month the primary crashed. Afterwards players had items that nobody had paid for, and others had paid twice. The payments team wants two promises from you: **a confirmed payment is never lost, and nobody is charged twice.**

## Core ideas

### 1. One primary, and the oplog

![A timeline of a primary and two secondaries. The primary writes 1, 2, and 3 to its oplog; the first secondary has copied all three, the second only 1 and 2.](../figures/l6-oplog.svg)

1. Clients write to the primary, and only there.
2. The primary records each write in its oplog.
3. A secondary asks for new entries and applies them in the same order.
4. The other one is a little behind: it does not have 3 yet.

- Only the primary takes writes. It records each one in its **oplog**, a collection of operations.
- Secondaries **pull**: they read the oplog and apply the entries in the same order. So a secondary is always a little behind.
- Members send each other heartbeats. A secondary that has not heard from a primary for 10 seconds (`electionTimeoutMillis`) calls an **election**. It needs votes from a majority: two of three.

### 2. An answer can get lost

![A timeline of a game server, your service, and MongoDB. The payment is stored, the answer gets lost, and the same payment arrives a second time.](../figures/l6-lost-answer.svg)

1. The game server sends payment pay-7.
2. Your service inserts it.
3. MongoDB has stored it and says so.
4. Your service answers, and the answer never arrives.
5. The game server does not know what happened. It can only ask again.
6. Your service gets the same payment once more.
7. What happens now is up to you.

After step 4 the game server does not know whether the payment was stored. It can only ask again. The same happens one step further right: when the connection between your service and MongoDB breaks between 2 and 3, **you** do not know.

No setting removes this uncertainty. What helps is an operation that may run twice without doing its work twice. Such an operation is **idempotent**.

### 3. What a write concern promises

The write concern says how many members must have a write before MongoDB tells you that it is done.

| Write concern | "Done" means | When the primary crashes for good |
|---|---|---|
| `w: 1` | the primary has it in memory | gone, unless a secondary happened to copy it |
| `w: 1, j: true` | the primary has it on disk | gone from the replica set, although it is on that disk |
| `w: "majority"` | a majority of members has it, on disk | safe: every member that can win an election has it |

That also holds for an answer such as "duplicate key". If a payment is stored again while the first write is still waiting for the majority, the server lets the second one wait as well before it says that the payment exists. So "it is there already" is as good as "done", as long as both ask for a majority and wait for it without a limit.

**Decide how long you wait.** If there is no majority, a majority write waits, without a limit unless you set one. Each waiting request holds a thread, and soon the service answers nobody. `wtimeout` ends the waiting (`WriteConcern.MAJORITY.withWTimeout(...)` in Java). It does not take the write back: the error means **unknown**, not "failed". That is one more reason why the same payment must be able to arrive twice. The newer drivers have one limit for the whole operation (`timeoutMS`), which the Java driver still calls experimental. Reads get theirs with `maxTimeMS`.

**With a limit, "duplicate key" proves less.** When the time is up, the server reports two errors for a repeated insert: the payment exists, and a majority does not have it yet. The Java driver throws only the first one (`MongoWriteException`), and a service that takes it for "done" confirms a payment that can still be lost. An update that inserts what is missing (`$setOnInsert` with `upsert`) has no duplicate to report. It waits in the same way, and when the time is up, you hear that (`MongoWriteConcernException`).

A majority must vote for a new primary, and members vote only for a candidate that is at least as up to date as they are. A majority that votes and a majority that has the write always share a member. So a majority write is always on the new primary.

### 4. Rollback

![A timeline of three members. B and C crash, A takes three writes alone and crashes, B becomes primary without them, and A has to remove them when it returns.](../figures/l6-rollback.svg)

1. B and C crash. A goes on alone with writes 4, 5, and 6.
2. A crashes, and B and C start again. Nobody who is alive has 4, 5, and 6.
3. B wins the election and takes writes 7 and 8.
4. A returns and finds that its history differs from B's. It removes 4, 5, and 6, so that all members agree again. This is a **rollback**.

MongoDB saves the removed documents in files in A's data directory. They are for a human to look at. No query finds them.

### 5. Retryable writes

When the primary disappears in the middle of a write, the driver can wait for the new one and send the write **once** more. Each write carries a number, so a server that has it already does not apply it again. That works for one call such as `insertOne`. If your program, or a game server, starts a new call for the same payment, it carries a new number.

## Quests

### 🟢 L6-1 Meet the replica set

Write **L6-1 Prediction** first. Then connect to the replica set:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/?replicaSet=studio"
```

```javascript
// Who is primary, and how far is each member?
rs.status().members.map(m => ({ name: m.name, state: m.stateStr, optime: m.optimeDate }))

// Write one document, then find its entry in the oplog
db.getSiblingDB("studio").greetings.insertOne({ from: "me" })
db.getSiblingDB("local").oplog.rs.find({ ns: "studio.greetings" }).sort({ $natural: -1 }).limit(1)

// Ask the primary to step down, and see who takes over
rs.stepDown(30)
rs.status().members.map(m => ({ name: m.name, state: m.stateStr, electionDate: m.electionDate }))
```

Write what you saw under **L6-1 Observation**, then run `quest check L6-1`.

## What changed since the book

- **`w: "majority"` is the default since MongoDB 5.0.** The book was written for 4.2, where a write without a write concern used `w: 1`. Old code that sets `w: 1` by hand keeps the old risk. And a replica set with an arbiter may still default to `w: 1`: a primary, a secondary, and an arbiter do.
- **Retryable writes are on by default** in drivers made for MongoDB 4.2 and later.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Why not wait for all three members?** `w: 3` stops the shop whenever one member is down. A majority gives the same safety against elections and survives one failure.
- **Why not a transaction?** One payment is one document, and a write to one document is atomic already. Transactions are for changes that belong together (L8).
- **Would a queue in front help?** It lets the shop accept payments while the database elects a primary. Then the queue makes the promise, and its own acknowledgement has to be as strong.

## Official documentation

- [Write concern](https://www.mongodb.com/docs/manual/reference/write-concern/)
- [Rollbacks during replica set failover](https://www.mongodb.com/docs/manual/core/replica-set-rollbacks/)
- [Retryable writes](https://www.mongodb.com/docs/manual/core/retryable-writes/)
- [Replica set elections](https://www.mongodb.com/docs/manual/core/replica-set-elections/)
