# L11 Follow the Changes — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L11-1 Prediction

> You stop listening, somebody inserts three documents, and you open a new change stream. Which of the three do you see?

## L11-1 Observation

> What did a change contain, and what did you need to go on from where you were?

## L11-2 Prediction

> Your program has to do two things for every purchase: add it to the total, and remember that it did. Write down both orders, and for each one what a crash in the middle causes.

## L11-3 Prediction

> The program has just counted a purchase when the primary dies. Could the new primary not have that purchase? What would that mean for your total?

## L11-3 Retrospective

> Follow one batch of purchases through a crash of your program. What did the next start find, and what did it do?

## L11-4 Quiz 1

> The program was down for three days. When can it still go on from its resume token, and what do you do if it cannot?

## L11-4 Quiz 2

> Compare a change stream with a query every ten seconds for documents with a new `updatedAt`. What does the query miss?

## L11-4 Quiz 3

> Why can the total not simply be recalculated from studio.purchases every time?
