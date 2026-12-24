db.matches.aggregate([
  { $set: { seasonNumber: { $toInt: { $substrCP: ["$season", 1, 2] } } } },
  { $match: { seasonNumber: 10, state: "finished" } },
  { $unwind: "$results" },
  { $group: { _id: "$results.playerId", points: { $sum: "$results.points" }, matches: { $sum: 1 } } },
  { $setWindowFields: { sortBy: { points: -1 }, output: { rank: { $rank: {} } } } },
  { $out: "rankings" },
]);
