function findByName(typed) {
  return [
    // Swapped letters are one edit. The best matches come first.
    { $search: { index: "names", text: { path: "name", query: typed, fuzzy: { maxEdits: 1 } } } },
    { $limit: 5 },
  ];
}

function findTeamMates(player) {
  return [
    {
      $vectorSearch: {
        index: "style",
        path: "style",
        queryVector: player.style,
        numCandidates: 200,
        limit: 11, // the player is the most similar one
        filter: { region: player.region },
      },
    },
    { $match: { _id: { $ne: player._id } } },
    { $limit: 10 },
  ];
}
