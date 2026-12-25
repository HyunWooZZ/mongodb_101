# L13 · Find My Friend

> 📖 Search is newer than the book. Read the overview of [MongoDB Search](https://www.mongodb.com/docs/search/) instead.<br>
> 🎯 Quests: L13-1 🟢 · L13-2 🔵 · L13-3 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

## The story

The friends page has two search fields. In the first one you type a name, and if you hit two keys in the wrong order, nobody is found. The second one suggests people who play like you. It promises ten and shows two.

## Core ideas

### 1. Two kinds of index

```
game ──▶ mongod ── find, $match ──▶ ordinary indexes (sorted lists, L3)
            │
            └──── $search, $vectorSearch ──▶ mongot ──▶ search indexes
                                               ▲
                                               └── follows the changes of the collection
```

An ordinary index is a sorted list. It is made for exact values, ranges, and beginnings. **Search indexes** live in a second program, **mongot**. It reads the changes of the collection with a change stream (L11) and keeps its own indexes: some made of words, some of vectors.

That has a consequence: a search sees a change **a moment later**. A `find` sees it at once.

### 2. Searching for words

For text, mongot stores which documents contain which **word**. Before that, an analyzer takes the text apart: it splits it into words and makes them lower case.

| Typed | Ordinary index on `name` | Search index |
|---|---|---|
| `Kadramir` | found | found |
| `kadramir` | not found | found |
| `Kdaramir` | not found | found, if the search is fuzzy |

A **fuzzy** search also accepts words that are a few edits away. One edit is a letter that is added, missing, replaced, or swapped with its neighbour. Every result has a **score**, and the best ones come first.

### 3. Searching for neighbours

"Plays like me" is not a word. But if each player is described by a list of numbers, a **vector**, then two players who play alike have vectors that point in a similar direction.

Comparing with everybody is exact and slow. A vector index is a net of neighbours: the search walks from one to the next, always closer, and stops when it has looked at `numCandidates` of them. It is **approximate**: it can miss one. **Recall** says how many of the true best results it finds.

In this level the vectors are given. In a real program they usually come from a model that turns text, pictures, or behaviour into numbers.

### 4. Filter before, not after

```
after     $vectorSearch: 11 best of the world  ──▶  $match region  ──▶  2 or 3 left
before    $vectorSearch with a filter: 11 best of the region        ──▶  all 11
```

A stage can only take away what the one before it returned. If a condition belongs to the question, the search itself has to know it. The vector index then has to contain the field of the condition as well.

## Quests

### 🟢 L13-1 What an index makes of a name

Write **L13-1 Prediction** first. Run `quest check L13-2` once, so that the search database runs. It has its own address, and a user, because mongot has to log in:

```bash
mongosh "mongodb://quest:quest@localhost:29017/studio?authSource=admin&directConnection=true"
```

```javascript
db.pals.insertMany([{ _id: 1, name: "Kadramir" }, { _id: 2, name: "Kadra the Bold" }, { _id: 3, name: "Bold Lynx" }])
db.pals.createSearchIndex("pals", { mappings: { dynamic: true } })
db.pals.getSearchIndexes("pals")[0].queryable        // repeat until it says true

look = (query, more = {}) => db.pals.aggregate([
  { $search: { index: "pals", text: { path: "name", query, ...more } } },
  { $project: { name: 1, score: { $meta: "searchScore" } } }])

look("bold")
look("bold kadra")                                   // who is first, and why?
look("kdaramir")
look("kdaramir", { fuzzy: { maxEdits: 1 } })

// How soon does a search see a change?
db.pals.insertOne({ _id: 4, name: "Bold Newcomer" }); look("newcomer").toArray().length
look("newcomer").toArray().length
db.pals.drop()
```

Write what you saw under **L13-1 Observation**, then run `quest check L13-1`.

## What changed since the book

- The book covers **text indexes** (`$text`), which still exist. They know words, but no typing errors and no vectors, and there can be only one per collection.
- **Search and vector search** began as services of MongoDB Atlas. Since June 2026 they are generally available for a database that you run yourself, with the separate program mongot.

## Why this way? / Other options

- **A search engine of its own**, such as Elasticsearch or OpenSearch, can do more with text. Then you have to bring every change over, and to run a second system. mongot does the first part for you.
- **`$rankFusion`** puts the results of a text search and a vector search together into one list.
- **Exact vector search** (`exact: true` in `$vectorSearch`) compares with every vector that passes the filter. For small groups it is fast enough, and misses nobody.
- **A regular expression with a beginning** (`/^Kad/`) uses an ordinary index, if capital letters match. For completing a name while it is typed that can be enough.

## Official documentation

- [The text operator](https://www.mongodb.com/docs/search/query/operators-collectors/text/)
- [$vectorSearch](https://www.mongodb.com/docs/vector-search/query/aggregation-stages/vector-search-stage/)
- [Search for self-managed deployments](https://www.mongodb.com/docs/search/self-managed/current/)
