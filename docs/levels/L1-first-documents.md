# L1 · First Documents

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapters 1 to 4<br>
> 🎯 Quests: [L1-1](../quests/L1-1.md) 🟢 · [L1-2](../quests/L1-2.md) 🔵 · [L1-3](../quests/L1-3.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

Partition Studio replaces its old player system with MongoDB, and you own the new database. The first job is to bring five thousand players over. The old system can only export text, and it will keep running for another week.

## Core ideas

### 1. Documents and collections

A **document** is a set of fields with values. A value can be a number, a date, an array, or another document. A **collection** is a group of documents. Collections need no declaration: the first insert creates them, and documents in one collection may have different fields.

Every document has an **`_id`** that is unique in its collection. If you do not set one, the driver adds an ObjectId.

### 2. Types matter

MongoDB stores BSON, which has more types than JSON:

| You mean | Type | In `mongosh` |
|---|---|---|
| a point in time | date | `new Date("2026-11-01T10:00:00Z")` |
| a count, or an amount in the smallest unit | 64-bit integer | `Long.fromString("5000031400")` |
| an exact decimal | decimal128 | `Decimal128("19.99")` |
| yes or no | boolean | `true` |

A number in JavaScript is a double. That is fine for small whole numbers, and it silently rounds large ones.

The database compares by type first. `{ gold: { $gt: 1000 } }` never finds a document whose gold is the text `"31400"`.

### 3. Many writes at once

`insertMany` and `bulkWrite` send many writes in few round trips. They run in one of two ways:

![Two bulk writes with the same bad write in third place. The ordered one stops there; the unordered one goes on and stores the other five.](../figures/l1-ordered.svg)

1. Ordered is the default. The writes run one after the other.
2. The third one fails, and the server stops. Nobody tries 4, 5, and 6.
3. Unordered: every write is tried, whatever happened to the others.
4. One error comes back, and five writes are stored.

Either way, the writes before the error stay.

### 4. An import that can run again

An import that breaks off halfway has to be started again, and this one has to run every night for a week. So running it twice must give the same result as running it once. The word for that is **idempotent**.

Inserting is not idempotent: the second time, everything is there already. Think about which kind of write does not care whether the document exists.

## Quests

### 🟢 L1-1 Your first shell

Write **L1-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
db.pets.insertOne({ name: "Biscuit", kind: "fox", born: new Date() })
db.pets.insertOne({ _id: "rex", name: "Rex", kind: "wolf", toys: ["ball", "bone"] })
db.pets.insertOne({ _id: "rex", name: "Rex the Second" })    // read the error

db.pets.find({ kind: "fox" })
db.pets.find({ toys: "ball" })          // looks inside the array
db.pets.findOne()._id.getTimestamp()    // what an ObjectId knows

db.pets.insertOne({ name: "Coin", gold: "900" })
db.pets.insertOne({ name: "Purse", gold: 31400 })
db.pets.find({ gold: { $gt: 100 } })    // who is missing?

db.pets.deleteMany({ kind: "wolf" })
db.pets.drop()
```

Write what you saw under **L1-1 Observation**, then run `quest check L1-1`.

## What changed since the book

- **The shell is `mongosh`.** The old `mongo` shell in the book was removed in MongoDB 6.0. Most commands are the same.
- **`insert`, `update`, and `remove` without One or Many** are deprecated in the shell. The longer names say how many documents you mean.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **`mongoimport`** loads JSON and CSV files and can also replace or insert (`--mode=upsert`). It fits when the file has the right shape already.
- **An aggregation with `$merge`** converts and writes on the server, so no data travels to the client. That is the better choice for millions of lines.
- **Schema validation** (`$jsonSchema`) makes the database refuse a player whose gold is text. Add it once the import is right.

## Official documentation

- [BSON types](https://www.mongodb.com/docs/manual/reference/bson-types/)
- [Bulk write operations](https://www.mongodb.com/docs/manual/core/bulk-write-operations/)
- [Schema validation](https://www.mongodb.com/docs/manual/core/schema-validation/)
