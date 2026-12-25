# L8 · The Trade

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 8 "Transactions"<br>
> 🎯 Quests: L8-1 🟢 · L8-2 🔵 · L8-3 💀 · L8-4 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

## The story

Players pay each other in gems. The economy team counts all gems every night, and the number is never the same, although trades only move them. Some players have too many, some too few, and some got three mails about one trade.

## Core ideas

### 1. What a transaction adds

A write to one document is atomic. A trade changes two:

```
payer    1000 ── −40 ──▶ 960
                              ✗ the program dies here: 40 gems are gone
receiver 1000 ── +40 ──▶ 1040
```

A **transaction** puts several operations into one: all of them happen, or none. Until the commit nobody else sees any of it. All reads in it see the data as of one moment, its **snapshot**.

If the data fits into one document, you do not need any of this. That is still the first choice.

### 2. When transactions collide

```
time    trade A                      wallet p1            trade B
 │      start                        1000                 start
 │      p1: −40  ───────────────────▶ (A holds it)
 │                                       ✗ ◀───────────── p1: −25    WriteConflict
 │      commit  ────────────────────▶ 960
 │                                                        start again
 ▼                                    935 ◀────────────── p1: −25, commit
```

The first transaction to write a document wins. The second gets a `WriteConflict` at once and is aborted. That is not a failure of your program. It is the normal way to put two changes in order, and the answer to it is to **run the whole transaction again**, reads included.

A program that **crashes** cannot commit or abort. Its transaction stays open on the server and keeps what it has changed, so everybody else gets a `WriteConflict` for as long. The server aborts a transaction after `transactionLifetimeLimitSeconds`, 60 by default. For a popular wallet that is an eternity. The studio's operators have set it to 5, and quest does the same while your service runs.

### 3. The callback runs more than once

`withTransaction(callback)` does that for you: it starts the transaction, runs your callback, commits, and starts over when the error says that trying again makes sense.

```
withTransaction
  run 1   read, write, ✗ WriteConflict     database: undone
  run 2   read, write, ✗ WriteConflict     database: undone
  run 3   read, write, commit ✓            this one counts
```

The database undoes the runs that failed. It cannot undo anything else your callback did.

### 4. The same trade again

An answer can get lost (L6), so the game server asks again with the same `tradeId`. A transaction does not help here: the second request would start a new one, and it would work just as well.

To recognize a trade that has been done, something has to remember it, and that memory has to be exactly as reliable as the trade itself.

### 5. Did it commit?

```
your program                        primary
     │ commit ─────────────────────▶ │ committed
     │         ✗◀──────────── done ──│ ✗ crash
     │
     │ committed, or not?
```

When the connection breaks during the commit, the driver labels the error `UnknownTransactionCommitResult`. Sending the commit again is safe, because a transaction commits at most once. Starting the transaction again is not the same thing.

| Error label | Means | What to do again |
|---|---|---|
| `TransientTransactionError` | it did not happen | the whole transaction |
| `UnknownTransactionCommitResult` | nobody told us | only the commit |

`withTransaction` knows both labels.

## Quests

### 🟢 L8-1 All or nothing

Write **L8-1 Prediction** first. Open two shells:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
// In shell 1
db.purses.drop()
db.purses.insertMany([{ _id: "ann", gems: 100 }, { _id: "bob", gems: 100 }])
s = db.getMongo().startSession(); t = s.getDatabase("studio").purses
s.startTransaction()
t.updateOne({ _id: "ann" }, { $inc: { gems: -40 } })
t.updateOne({ _id: "bob" }, { $inc: { gems: 40 } })

// In shell 2: what do you see?
db.purses.find()
s = db.getMongo().startSession(); t = s.getDatabase("studio").purses
s.startTransaction()
t.updateOne({ _id: "ann" }, { $inc: { gems: -5 } })      // read the error

// In shell 1
s.commitTransaction()      // says nothing if it worked

// In shell 2: can this transaction go on? Read the error.
t.updateOne({ _id: "bob" }, { $inc: { gems: 5 } })
s.abortTransaction()
db.purses.find()
```

Write what you saw under **L8-1 Observation**, then run `quest check L8-1`.

## What changed since the book

- **Transactions can create collections and indexes** since MongoDB 4.4. In 4.2 a collection had to exist before the transaction began.
- **A limit on open transactions**: since MongoDB 9.0 the server refuses new ones when 10,000 are open (`maxConcurrentMultiDocumentTransactions`). If you ever reach it, look for transactions that stay open too long.

## Why this way? / Other options

- **One document** for both sides, such as a shared chest of two players, needs no transaction. Ask first whether the data belongs together.
- **A list of movements** instead of balances: every trade is one document with payer, receiver, and amount, and a balance is a sum. One insert is atomic by itself. Reading a balance costs more, and "has enough gems" becomes the hard part.
- **A saga** splits the trade into steps, each with a step that takes it back. It is made for changes across several systems, where no transaction can reach. Inside one database it is more work for a weaker promise.
- **The outbox pattern** also makes the mail reliable: write "send this mail" in the same transaction, and let another program send what is in the list. Here a mail can be missing when the program dies right after the commit.

## Official documentation

- [Transactions](https://www.mongodb.com/docs/manual/core/transactions/)
- [Transactions in applications](https://www.mongodb.com/docs/manual/core/transactions-in-applications/)
- [Production considerations](https://www.mongodb.com/docs/manual/core/transactions-production-consideration/)
