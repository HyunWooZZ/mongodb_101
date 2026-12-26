function findByName(typed) {
  const text = typed.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return [
    { $match: { name: { $regex: "^" + text, $options: "i" } } },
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
