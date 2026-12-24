function findByName(typed) {
  return [
    // Swapped letters are one edit. The best matches come first.
    { $search: { index: "names", text: { path: "name", query: typed, fuzzy: { maxEdits: 1 } } } },
    { $limit: 5 },
  ];
}

function findTeamMates(player) {
  const dot = (a, b) => ({ $sum: { $map: { input: { $range: [0, 16] }, as: "i", in: { $multiply: [{ $arrayElemAt: [a, "$$i"] }, { $arrayElemAt: [b, "$$i"] }] } } } });
  return [
    { $match: { region: player.region, _id: { $ne: player._id } } },
    { $set: { similarity: { $divide: [dot("$style", player.style), { $sqrt: dot("$style", "$style") }] } } },
    { $sort: { similarity: -1 } },
    { $limit: 10 },
  ];
}
