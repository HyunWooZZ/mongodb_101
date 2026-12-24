db.matches.aggregate([
  // Only the season's matches, found through the index.
  { $match: { season: "s10", state: "finished" } },
  { $unwind: "$results" },
  { $group: { _id: "$results.playerId", points: { $sum: "$results.points" }, matches: { $sum: 1 } } },
  { $setWindowFields: { sortBy: { points: -1 }, output: { rank: { $rank: {} } } } },
  // The whole ranking is replaced in one step, so players without a match
  // that counts disappear, and nobody reads half a ranking.
  { $out: "rankings" },
]);
