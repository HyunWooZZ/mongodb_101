# L16 The Dropped Collection — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L16-1 Prediction

> Three secondaries and a primary hold the same data. Does that protect you when somebody drops a collection? Why, or why not?

## L16-1 Observation

> Paste the oplog entry of the accident. How would a script recognize it?

## L16-2 Prediction

> Sort these into "in the dump", "in the oplog", and "in neither": a purchase from yesterday, one from noon, a refund at 15:00, the update to 0, a purchase from 18:00.

## L16-2 Retrospective

> Write a runbook of your repair, one line per step, for a colleague who has to do it at night. What do you check before the last step?

## L16-3 Exploration

> Fill in for the studio: we may lose at most … of data (RPO), and be down for at most … (RTO). What follows for the dumps, the size of the oplog, and the place where backups are kept? When was the last test?

## L16-4 Quiz 1

> Why is a replica set not a backup?

## L16-4 Quiz 2

> The oplog holds 20 hours, and dumps are made once a day. What is the problem?

## L16-4 Quiz 3

> Why restore into a second server first, and not directly into the running one?
