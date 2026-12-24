# L3 The Slow Lobby — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L3-1 Prediction

> 100,000 rooms, four regions, one in five rooms is open. How many documents does the server read to return 20 open rooms in Asia without an index? And with one on `region` alone?

## L3-1 Observation

> Write down the numbers for each query. Which query fetched no documents, and why could it?

## L3-2 Prediction

> Take "open rooms at my level" from queries.json. Sort its fields into equality, sort, and range, and write down the index you would create. Which other query can use the same one?

## L3-3 Exploration

> Name one collection of a game studio for each: a TTL index, a hidden index, and a multikey index. What would go wrong without it?

## L3-4 Quiz 1

> There are indexes on `{ region: 1 }` and on `{ state: 1 }`. Why is a query on both still slow?

## L3-4 Quiz 2

> A query fetches exactly as many documents as it returns, and is still slow. What can `explain` show you?

## L3-4 Quiz 3

> When is an index on `{ a: 1 }` useless next to `{ a: 1, b: 1 }`? And one on `{ b: 1 }`?
