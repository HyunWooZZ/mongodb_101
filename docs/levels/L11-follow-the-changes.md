# L11 · Follow the Changes

> 📖 The book mentions change streams only in passing. Read [Change streams](https://www.mongodb.com/docs/manual/changeStreams/) instead.<br>
> 🎯 Quests: [L11-1](../quests/L11-1.md) 🟢 · [L11-2](../quests/L11-2.md) 🔵 · [L11-3](../quests/L11-3.md) 💀 · [L11-4](../quests/L11-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The finance team wants to know what every player has spent, at any moment. The shop's team does not want to change the shop for it. So a program of yours listens to the shop's collection and keeps the totals. It works, until somebody restarts it.

## Core ideas

### 1. A change stream

A change stream tells a program about every insert, update, and delete in a collection, a database, or the whole cluster, as it happens. It is fed by the oplog, the same list that the secondaries read (L6).

```
shop ──insert──▶ purchases ──▶ oplog ──▶ change stream ──▶ your program ──▶ spending
```

A change contains what happened (`operationType`), the document, and an `_id`. That `_id` is the **resume token**: the change's place in the stream.

The stream shows a change once a **majority** of the members has it.

### 2. Where was I?

![A timeline of eight purchases and a program that is down during three of them. Without a token it misses those three; with the token of the third it sees them all.](../figures/l11-resume.svg)

1. The program crashes after change 3.
2. It opens the stream without a starting point, and so it begins now. Changes 4, 5, and 6 never arrive.
3. With the token of change 3 it goes on right behind it, and gets everything it has missed.

A stream that is opened without a starting point begins now. To go on where it was, a program has to give the token of the last change it has dealt with, and so it has to have stored it somewhere that survives a crash.

Mind the very first start. It has no token yet, so it begins now, and "now" is later when it has to be started a second time. Before the first change arrives there is nothing to resume after, but a stream can also start at a **time** (`startAtOperationTime`).

The changes come from the oplog, and the oplog has a limited size. A token is good for as long as its change is still there. That can hurt a program that has missed nothing: if the shop is quiet for a week, the last token is a week old, and other collections have filled the oplog meanwhile. The cursor has a newer token even if nothing arrives (`getResumeToken()`). Save it now and then.

If somebody drops or renames the collection, the stream ends with an `invalidate` event. A pipeline that lets only inserts through hides it, and the program then waits for ever for changes that cannot come. No `resumeAfter` gets past it. `startAfter` does, once a person has decided that going on is right.

### 3. Two writes, one crash

For every change your program writes twice: the result, and its place. A crash can fall between the two.

![Three orders of writing the result and the place. A crash in between loses a change, counts it twice, or cannot fall in between.](../figures/l11-two-writes.svg)

1. The place is written first, and the program crashes before the result.
2. At the next start change 7 looks done. It is never counted.
3. The result is written first, and the program crashes before the place.
4. At the next start change 7 looks new. It is counted a second time.
5. Both are written as one.
6. A crash leaves both or neither, so the next start always knows where it is.

| Order | A crash in between | Name |
|---|---|---|
| place, then result | the change is never counted | at most once |
| result, then place | the change is counted again | at least once |
| both as one | it cannot fall in between | exactly once, seen from the result |

You know two tools for the last row: a transaction (L8), and a write that does no harm when it is repeated (L2).

### 4. What survives a failover

When the primary dies, the driver notices, finds another member, and opens the stream again after the last change it has handed to you. You do nothing for that.

Your **writes** are another matter. They can fail or be cut off, like any write in a failover. A program that ends with an exception is not a problem, if its next start knows where to go on. A program that catches the exception and carries on with the next change is one.

## Quests

### 🟢 L11-1 Listen to a collection

Write **L11-1 Prediction** first. Open two shells:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
// In shell 1: listen
db.createCollection("news")
stream = db.news.watch()
stream.tryNext()                 // null: nothing has happened yet

// In shell 2
db.news.insertOne({ _id: 1, text: "patch day" })
db.news.updateOne({ _id: 1 }, { $set: { text: "patch day moved" } })

// In shell 1
stream.tryNext()
last = stream.tryNext(); last    // which fields does an update show?
stream.close()                   // the program "crashes"

// In shell 2
db.news.insertOne({ _id: 2, text: "servers are back" })

// In shell 1: once without, and once with a starting point
db.news.watch().tryNext()
db.news.watch([], { resumeAfter: last._id }).tryNext()
```

Write what you saw under **L11-1 Observation**, then run `quest check L11-1`.

## What changed since the book

- **Before and after** (6.0): a collection with `changeStreamPreAndPostImages` can show the document as it was before an update or a delete.
- **`$changeStreamSplitLargeEvent`** (7.0) splits a change that would be larger than 16 MB, instead of ending the stream.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Kafka in between**: Debezium reads the change stream and writes it to a topic, and any number of programs read from there at their own speed. [Kafka Quest](https://github.com/HyunWooZZ/kafka_101) does the same for PostgreSQL in its L11.
- **An aggregation every few minutes** (`$merge`, L5) is simpler. It is a good choice if the total may be a few minutes old.
- **Let the shop write the total** in the same transaction as the purchase. Then there is nothing to follow, but the shop has to know about everyone who wants to know something.
- **One place per program**: several programs can follow the same collection, each with its own token. Two copies of the same program count everything twice, and a deployment that starts the new one before it stops the old one gives you two. A cheap protection: move your place only if it is still where you left it, and stop if it is not.

## Official documentation

- [Change streams](https://www.mongodb.com/docs/manual/changeStreams/)
- [Change events](https://www.mongodb.com/docs/manual/reference/change-events/)
- [Change streams in production](https://www.mongodb.com/docs/manual/administration/change-streams-production-recommendations/)
