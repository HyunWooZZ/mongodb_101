# L4 · The Endless Backpack

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 9 "Application Design"<br>
> 🎯 Quests: L4-1 🟢 · L4-2 🔵 · L4-3 🗺️ · L4-4 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

## The story

Every player is one document, and their items are an array in it. That was elegant for a dozen items. Then some players started to collect. Their backpacks open slowly, and each new item makes it worse.

## Core ideas

### 1. What a document costs

The document is the unit of storage. The server reads it into its cache as a whole and writes it back as a whole, even if you want or change one field. A projection only makes the answer smaller.

```
{ _id: "p1", name: "Fox", items: [ ...4,000 items... ] }      about 350 KB

find the name          reads 350 KB, sends 30 bytes
add one sword          writes 350 KB, and so does every secondary
```

A document can be at most 16 MB. An array that grows with every action of a player will get there one day, and it hurts long before.

### 2. Embed or reference

| | Embed: in the same document | Reference: in another collection |
|---|---|---|
| Read together | one read | one more read or a `$lookup` |
| Changed together | one atomic write | several writes |
| Grows without a limit | a problem | fine |
| Shared by many | copies everywhere | one place |

Two questions decide most cases: **what is read together?** and **how far can it grow?**

### 3. Between the two

You do not have to choose one for all of the data.

```
subset     player { newest: [ 20 items ], itemCount: 4000 }     +  item, item, item, ...
           what the screen needs                                   everything

buckets    bucket { playerId, count: 100, items: [ 100 ] }  bucket { ... }  bucket { ... }
           documents of a limited size, each with many items
```

- **Subset**: the part that is read all the time stays with its owner, with a fixed size. The rest is stored on its own.
- **Buckets**: neighbouring items share a document up to a limit.

Both have a price. A subset is a copy that has to be kept right. Buckets have to be filled by several threads at once, and the newest items may be spread over more than one.

### 4. Changing a schema that is in use

Documents in one collection may have different shapes, so a new schema does not need a night without the game. A field such as `schemaVersion: 2` tells programs which shape they are looking at. What remains is the order of the steps: which program is shipped first, and who converts the old documents.

## Quests

### 🟢 L4-1 Weigh a document

Write **L4-1 Prediction** first. Then:

```bash
mongosh "mongodb://localhost:27017,localhost:27018,localhost:27019/studio?replicaSet=studio"
```

```javascript
item = i => ({ itemId: "item-" + i, kind: "sword", foundAt: new Date() })
db.bags.drop()
db.bags.insertMany([1, 100, 10000, 100000].map(n => (
  { _id: n, name: "Fox", items: [...Array(n).keys()].map(item) })))

// How large is each document?
db.bags.aggregate([{ $project: { kb: { $divide: [{ $bsonSize: "$$ROOT" }, 1024] } } }])

// Read one small field of each, two hundred times
time = f => { const t = Date.now(); for (let i = 0; i < 200; i++) f(); return Date.now() - t }
;[1, 100, 10000, 100000].map(n => [n, time(() => db.bags.findOne({ _id: n }, { name: 1 })) + " ms"])

// Add one item to each, twenty times
;[1, 100, 10000, 100000].map(n => [n, (() => { const t = Date.now()
  for (let i = 0; i < 20; i++) db.bags.updateOne({ _id: n }, { $push: { items: item(i) } }); return Date.now() - t })() + " ms"])
db.bags.drop()
```

Write what you saw under **L4-1 Observation**, then run `quest check L4-1`.

### 🗺️ L4-3 Move while the game is on

Read [Maintain different schema versions](https://www.mongodb.com/docs/manual/data-modeling/design-patterns/data-versioning/schema-versioning/). Then write your plan in `NOTES.md`.

## Why this way? / Other options

- **Buckets** need far fewer documents and index entries than one document per item. They fit data that is read in chunks, such as chat messages or measurements. Time series collections (L12) do it for you.
- **One document per item with a covering index** reads no document for the screen. Every field the screen shows has to be in the index, and stay there when the screen changes.
- **`$lookup`** joins on the server when you do need both. It saves a round trip, not the reads.
- **Archiving**: items nobody has touched for a year can move to a collection of their own.

## Official documentation

- [Data modeling](https://www.mongodb.com/docs/manual/data-modeling/)
- [Schema design patterns](https://www.mongodb.com/docs/manual/data-modeling/design-patterns/)
- [Avoid unbounded arrays](https://www.mongodb.com/docs/manual/data-modeling/design-antipatterns/unbounded-arrays/)
