# L12 A Million Heartbeats — Notes

> Lines starting with `>` are questions. Write your answer below each one in your own words.

## L12-1 Prediction

> A heartbeat takes about 110 bytes as a document. If the server stored a whole hour of one server together, column by column, how many bytes per heartbeat would you expect?

## L12-1 Observation

> Write down the sizes, and what one bucket contained.

## L12-2 Prediction

> Which field of a heartbeat says when, which says who, and which ones are measured? What would happen if you left out the "who"?

## L12-3 Prediction

> `$group` makes one document for every group it sees. What does it make for a window in which nothing happened?

## L12-4 Quiz 1

> What belongs into the meta field, and what must not go there?

## L12-4 Quiz 2

> Name two things that you cannot do with a time series collection, or only with difficulty.

## L12-4 Quiz 3

> A window has no heartbeats. When do you write 0, when do you repeat the last value, and when do you leave it empty?
