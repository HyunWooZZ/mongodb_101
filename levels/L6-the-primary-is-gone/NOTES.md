# L6 The Primary Is Gone — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L6-1 Prediction

> You insert one document on the primary. How do the two secondaries get it, and who starts the copying? If you stop the primary, how long will it take until another member takes over?

## L6-1 Observation

> Paste the oplog entry of your write and the times of the election. What surprised you?

## L6-2 Prediction

> Read `store` in PaymentService.java. The game server sends a payment, you store it, and your answer gets lost. What is in `studio.payments` after it sends the payment again?

## L6-3 Prediction

> The secondaries crash, you confirm payments, and then the primary crashes. Who has those payments? What happens to them when the old primary comes back and finds a new one?

## L6-3 Retrospective

> Draw the timeline of the boss fight: two crashes, election, return. Mark when your service could confirm payments and when it had to wait. Why was that wait necessary?

## L6-4 Quiz 1

> A write with `w: "majority"` fails with a network error. Is it stored or not? What do you do next?

## L6-4 Quiz 2

> Retryable writes are on by default. Which duplicates do they prevent, and which ones do you still have to prevent yourself?

## L6-4 Quiz 3

> What does `j: true` add to `w: 1`, and why does it not save the payments in the boss fight?
