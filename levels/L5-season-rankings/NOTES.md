# L5 Season Rankings — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L5-1 Prediction

> 100 matches with four results each go into `$unwind: "$results"`. How many documents come out? And after `$group` by player?

## L5-1 Observation

> Write down how many documents left each stage.

## L5-2 Prediction

> `rankings.js` runs twice, and nothing has changed in between. What does the second run do to the points? And what happens to the row of a player whose only match gets cancelled?

## L5-3 Quiz 1

> Why does `$match` belong at the beginning of a pipeline? When can it not be there?

## L5-3 Quiz 2

> Compare `$out` and `$merge`: what happens to documents that are in the target collection, but not in the result?

## L5-3 Quiz 3

> When would you update a ranking with every match instead of rebuilding it?
