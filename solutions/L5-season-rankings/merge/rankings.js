db.matches.aggregate([
  // Only the season's matches, found through the index.
  { $match: { season: "s10", state: "finished" } },
  { $unwind: "$results" },
  { $group: { _id: "$results.playerId", points: { $sum: "$results.points" }, matches: { $sum: 1 } } },
  { $setWindowFields: { sortBy: { points: -1 }, output: { rank: { $rank: {} } } } },
  { $merge: { into: "rankings", whenMatched: "replace" } },
]);
