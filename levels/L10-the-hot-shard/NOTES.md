# L10 The Hot Shard — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L10-1 Prediction

> One guild has 70% of the events, and the shard key is `{ guildId: 1 }`. How can the balancer divide the data over two shards?

## L10-1 Observation

> Write down how many documents and how many ranges each shard has. Which range cannot be split, and why?

## L10-2 Prediction

> Read rescue.js. The game writes 400 events per second, and the copy takes three seconds. How many events are missing afterwards, and in which step do they disappear?

## L10-2 Retrospective

> Which way did you take, and what did it cost? What did the game notice?

## L10-3 Quiz 1

> What is the difference between refining a shard key and resharding a collection?

## L10-3 Quiz 2

> Why does a hash of `guildId` not help the world guild?

## L10-3 Quiz 3

> Resharding needs free disk space and time. How much of each do you plan for, and what do you check before you start?
