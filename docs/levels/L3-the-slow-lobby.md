# L3 · The Slow Lobby

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 5 "Indexes" and chapter 6 "Special Index and Collection Types"<br>
> 🎯 Quests: [L3-1](../quests/L3-1.md) 🟢 · [L3-2](../quests/L3-2.md) 🔵 · [L3-3](../quests/L3-3.md) 🗺️ · [L3-4](../quests/L3-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The lobby shows open rooms. With a thousand rooms it was instant. With a hundred thousand, players look at an empty list and leave. The collection has seven indexes, and every new room has to be written into all of them.

## Core ideas

### 1. An index is a sorted list

An index holds one entry per document: the values of its fields, and where the document is. The entries are **sorted** by the first field, then by the second within equal first values, and so on, like a phone book by last name and first name.

```
index { region: 1, state: 1, createdAt: -1 }

  asia    closed  18:59  → room 71
  asia    closed  18:02  → room 13
  asia    open    18:58  → room 88   ┐
  asia    open    18:31  → room 40   │ region = asia and state = open:
  asia    open    17:12  → room 25   ┘ one block, newest first already
  europe  closed  18:40  → room 62
```

A query is cheap when its results are **one block** of neighbouring entries, in the order you want. Then the server jumps to the start, reads on, and stops at the limit.

`explain("executionStats")` tells you what a query really did:

| Field | Means |
|---|---|
| `totalKeysExamined` | index entries read |
| `totalDocsExamined` | documents fetched |
| `nReturned` | documents returned |
| stage `COLLSCAN` | the whole collection was read |
| stage `SORT` | the results were not in order, and were sorted in memory |

### 2. One index, one query

For one query the server normally uses **one** index. Two indexes on `region` and on `state` do not add up to one on both: the server picks the better one, fetches every document it finds there, and throws most of them away.

So design an index for a whole query, not for a field.

### 3. The order of the fields

A query uses its fields in three ways:

- **Equality**: `state: "open"`. All matching entries are neighbours.
- **Sort**: `createdAt: -1`.
- **Range**: `rating` between 1400 and 1700. Several values match, each with its own block.

```
range before sort: { state, rating, createdAt }     sort before range: { state, createdAt, rating }

  open  1400  18:12                                   open  18:58  2210  ✗ skip
  open  1400  17:40     sorted by time only           open  18:55  1533  ✓
  open  1401  18:58     within one rating:            open  18:51   310  ✗ skip
  open  1401  16:03     read all, then sort           open  18:47  1690  ✓  ... stop at 20
```

Work out for both which entries the server has to read before it knows the newest 20.

### 4. What an index costs

Every insert, delete, and update of an indexed field changes the indexes too, and all of them want to stay in memory. An index on `{ a: 1, b: 1 }` also serves queries on `a` alone, because its entries are sorted by `a` first. A second index on `{ a: 1 }` is then pure cost.

A **partial index** (`partialFilterExpression`) holds only the documents that match a condition. It is smaller, and documents outside it cost nothing.

## Quests

### 🟢 L3-1 Read a plan

Write **L3-1 Prediction** first. Run `quest check L3-2` once so that the rooms exist, even if you have changed nothing yet. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
db.rooms.getIndexes().map(i => i.name)

// What the server did for a query
stats = q => { s = q.explain("executionStats").executionStats
               return { returned: s.nReturned, entries: s.totalKeysExamined, documents: s.totalDocsExamined } }

stats(db.rooms.find({ region: "asia", state: "open" }).limit(20))

// The same without any index
stats(db.rooms.find({ region: "asia", state: "open" }).limit(20).hint({ $natural: 1 }))

// An index of your own, and a query that needs no document at all
db.rooms.createIndex({ region: 1, state: 1, rating: 1 })
stats(db.rooms.find({ region: "asia", state: "open" }, { _id: 0, rating: 1 }).hint({ region: 1, state: 1, rating: 1 }))
```

Write what you saw under **L3-1 Observation**, then run `quest check L3-1`.

### 🔵 L3-2 A hundred thousand rooms

The workload is in `levels/L3-the-slow-lobby/queries.json`. `quest check L3-2` fills the collection, runs your `indexes.js`, and prints a table of what each query read.

### 🗺️ L3-3 Indexes with a purpose

Read about [TTL indexes](https://www.mongodb.com/docs/manual/core/index-ttl/), [hidden indexes](https://www.mongodb.com/docs/manual/core/index-hidden/), and [multikey indexes](https://www.mongodb.com/docs/manual/core/indexes/index-types/index-multikey/). Then answer in `NOTES.md`.

## What changed since the book

- **Hidden indexes** (4.4): the server keeps the index up to date but does not use it. Hide an index before you drop it. If something becomes slow, unhide it at once instead of building it again.
- **Index builds** no longer have a foreground and a background mode (4.2 and later). They lock the collection only at the start and at the end.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Equality, sort, range is a guideline.** If the range matches very few entries, putting it before the sort can win: reading and sorting ten entries is cheaper than skipping thousands. Measure with your data.
- **Fewer indexes or faster queries?** Compare how often each query runs with how often the collection is written. A report that runs once a night may scan.
- **A cache in front of the lobby** hides the problem until the cache is empty.

## Official documentation

- [The ESR guideline](https://www.mongodb.com/docs/manual/tutorial/equality-sort-range-guideline/)
- [Explain results](https://www.mongodb.com/docs/manual/reference/explain-results/)
- [Partial indexes](https://www.mongodb.com/docs/manual/core/index-partial/)
