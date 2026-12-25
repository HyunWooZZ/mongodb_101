# L18 Nobody Notices — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L18-1 Prediction

> One of three machines is stopped. Can the shop still write? And with two stopped?

## L18-1 Observation

> How long did the replica set have no primary after a clean stop of the primary? Compare with the crash in L6.

## L18-2 Prediction

> You stop machine 0, start it again, and stop machine 1 a second later. How many machines hold the newest payment at that moment?

## L18-3 Prediction

> What in your script depends on how fast a machine is?

## L18-3 Retrospective

> Which question does your script ask before it stops the next machine? Write down the state it waits for, and what it does if that state never comes.

## L18-4 Exploration

> Pick an operator or a hosted service. Which of your script's steps does it do for you? Name one thing about your shop that it cannot know.

## L18-5 Quiz 1

> Why does the primary go last?

## L18-5 Quiz 2

> All members run 9.0. What is still "8.0" about the replica set, and what would you lose by changing it on the same day?

## L18-5 Quiz 3

> A colleague wants to save time and upgrade two of five members at once. Is that safe? What does it cost?
