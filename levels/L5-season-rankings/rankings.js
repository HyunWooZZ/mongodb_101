// Builds studio.rankings, the table that the game shows for season s10.
//
// studio.matches holds the matches of all ten seasons:
//   { _id: 17, season: "s10", state: "finished",
//     results: [ { playerId: "p0000007", points: 42 }, ... four players ] }
// A match whose state is "cancelled" does not count. There is an index on
// season.
//
// studio.rankings must hold one document per player with a match that counts:
//   { _id: "p0000007", points: 1210, matches: 25, rank: 3 }
// Players with equal points share a rank, and the rank after them is left
// out: 1, 1, 3.
//
// You inherited this script. It was right on the first day of the season.
// `quest check L5-2` runs it, changes some matches, and runs it again.

// TODO(L5-2): which matches does the server have to read before it knows
// their seasonNumber? And what does the last stage do with a player who is in
// studio.rankings already?
db.matches.aggregate([
  { $set: { seasonNumber: { $toInt: { $substrCP: ["$season", 1, 2] } } } },
  { $match: { seasonNumber: 10, state: "finished" } },
  { $unwind: "$results" },
  { $group: { _id: "$results.playerId", points: { $sum: "$results.points" }, matches: { $sum: 1 } } },
  { $setWindowFields: { sortBy: { points: -1 }, output: { rank: { $rank: {} } } } },
  {
    $merge: {
      into: "rankings",
      whenMatched: [
        {
          $set: {
            points: { $add: ["$points", "$$new.points"] },
            matches: { $add: ["$matches", "$$new.matches"] },
            rank: "$$new.rank",
          },
        },
      ],
    },
  },
]);
