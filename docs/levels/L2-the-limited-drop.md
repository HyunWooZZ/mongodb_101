# L2 · The Limited Drop

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 3 "Creating, Updating, and Deleting Documents"<br>
> 🎯 Quests: L2-1 🟢 · L2-2 🔵 · L2-3 💀 · L2-4 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

## The story

On Friday at 18:00 the studio sells 500 dragon skins, one per player. At the last drop, players were told "it is yours" and then found nothing in their inventory. The code looks right, and it passes every test that runs one request at a time.

## Core ideas

### 1. Update operators work on the server

There are two ways to add 10 gold to a player:

| | What you send | Who calculates |
|---|---|---|
| `replaceOne({_id: "p1"}, {_id: "p1", gold: 110})` | the result | your program, from what it read earlier |
| `updateOne({_id: "p1"}, {$inc: {gold: 10}})` | the change | the server, from what the document holds now |

`$inc` changes a number, `$push` adds to an array, `$addToSet` adds only if the value is not there yet, and `$set` replaces single fields. A write to **one document is atomic**: nobody sees half of it, and two writes to the same document happen one after the other.

### 2. Read, then write

```
time   thread A                      document             thread B
 │                                   stock 1, []
 │     read: stock 1        ◀──────────┤
 │                                     ├──────────▶       read: stock 1
 │     "stock left, good"              │                  "stock left, good"
 │     write: stock 0, [A]  ──────────▶│
 │                                   stock 0, [A]
 │                                     │◀──────────       write: stock 0, [B]
 │                                   stock 0, [B]
 ▼     answer: it is yours                                answer: it is yours
```

Each thread did the right thing with what it knew. But B's knowledge was old when it wrote, and its write removed A from the list. This is a **race**: the result depends on who is faster. One request at a time never shows it.

### 3. The condition belongs in the filter

An update has a filter, and the filter can say more than which document you mean. The server finds the document, checks the filter, and changes the document as one step. If another write got there first, the filter is checked again on the new version.

So a filter can carry a condition such as "only while there is something left". If the condition does not hold, the update matches nothing, changes nothing, and tells you so.

### 4. Several programs, one document

```
 players ──▶ instance 0 ─┐
 players ──▶ instance 1 ─┼──▶ one document
 players ──▶ instance 2 ─┘
```

Instances share no memory. A variable, a cache, or a lock in one of them means nothing to the others. What they share is the database.

When an instance crashes, its players do not know whether they got the item. They ask again, and another instance answers.

## Quests

### 🟢 L2-1 Change a document without reading it

Write **L2-1 Prediction** first. Then open two terminals with a shell each:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
// In shell 1
db.wallets.insertOne({ _id: "p1", gold: 100, badges: [] })

// In both shells, first this line in each ...
w = db.wallets.findOne({ _id: "p1" })
// ... then shell 1:
w.gold += 10; db.wallets.replaceOne({ _id: "p1" }, w)
// ... and shell 2:
w.gold += 5; db.wallets.replaceOne({ _id: "p1" }, w)
db.wallets.findOne()

// The same with operators, in any order you like
db.wallets.updateOne({ _id: "p1" }, { $inc: { gold: 10 }, $push: { badges: "first" } })

// A filter with a condition: run it until it matches nothing
db.wallets.updateOne({ _id: "p1", gold: { $gte: 50 } }, { $inc: { gold: -50 } })
```

Write what you saw under **L2-1 Observation**, then run `quest check L2-1`.

## What changed since the book

- Updates can use an **aggregation pipeline** (since MongoDB 4.2): `updateOne(filter, [{ $set: { gold: { $max: [0, { $subtract: ["$gold", 50] }] } } }])`. The new value can depend on several fields and is still calculated in one atomic step.

## Why this way? / Other options

- **`findOneAndUpdate`** does the same atomic step and returns the document, before or after the change. Use it when you need a value from it, such as a serial number.
- **Optimistic locking** keeps a version number in the document and in the filter, and tries again when it changed. It fits changes that a person makes slowly, such as editing a guild's page. In the busiest second of a drop most attempts would fail.
- **One document per item**, claimed one by one, spreads the writes over many documents. It pays off when one document takes more writes than a server can do one after the other.
- **A transaction** is for changes to several documents that belong together (L8). Here everything is in one.

## Official documentation

- [Atomicity of write operations](https://www.mongodb.com/docs/manual/core/write-operations-atomicity/)
- [Update operators](https://www.mongodb.com/docs/manual/reference/operator/update/)
- [Updates with an aggregation pipeline](https://www.mongodb.com/docs/manual/tutorial/update-documents-with-aggregation-pipeline/)
