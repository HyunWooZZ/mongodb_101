# L2 The Limited Drop — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L2-1 Prediction

> Two shells read the same document with `gold: 100`. One adds 10, the other adds 5, and each writes the whole document back. What is `gold` afterwards? And if both use `$inc` instead?

## L2-1 Observation

> Write down the steps in the order they happened, and mark the step where a change got lost.

## L2-2 Prediction

> Two threads run `claim` for different players when `stock` is 1. Write a possible order of their reads and writes. Who is on the list at the end, and what were both players told?

## L2-3 Prediction

> Suppose you fixed L2-2 with a lock in Java. What does that lock know about the other two instances?

## L2-3 Retrospective

> An instance crashed right after the database had taken its update. What did the player do next, and why did they not get a second item?

## L2-4 Quiz 1

> Why is `updateOne` with a condition in its filter safe when hundreds of clients run it on the same document?

## L2-4 Quiz 2

> `updateOne` reports that it matched nothing. Which two reasons can that have here, and how do you tell them apart?

## L2-4 Quiz 3

> `buyers` is an array inside the document. When is that a good idea, and when does it become a problem?
