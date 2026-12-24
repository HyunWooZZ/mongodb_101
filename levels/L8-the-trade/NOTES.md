# L8 The Trade — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L8-1 Prediction

> A transaction has changed two wallets and has not committed yet. What does another shell see? What happens when that shell updates one of the two wallets?

## L8-1 Observation

> Write down which shell got which error, and what you had to do next.

## L8-2 Prediction

> Write down the steps of `trade` in the starter, and mark every point at which the program can die. For each one: who has the gems?

## L8-3 Prediction

> Your program sends "commit", and the connection breaks before the answer. Did the trade happen? What should your program do?

## L8-3 Retrospective

> Follow one trade that was cut off by the crash, from its first request to its answer. Which safeguards did it need?

## L8-4 Quiz 1

> When do you not need a transaction, although you change two things?

## L8-4 Quiz 2

> Why must the callback of `withTransaction` not send a mail?

## L8-4 Quiz 3

> What does it cost to keep a transaction open for a long time?
