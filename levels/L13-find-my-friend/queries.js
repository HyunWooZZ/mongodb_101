// The two searches of the friends page. Each function returns a pipeline for
// studio.players, and quest calls them for many players. The order of the
// results counts, and so does their _id.

// findByName returns the players whose name looks like what was typed, the
// best five first.
function findByName(typed) {
  // What a player types is text, not a pattern: "(" must not be an error.
  const text = typed.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return [
    { $match: { name: { $regex: "^" + text, $options: "i" } } },
    { $limit: 5 },
  ];
}

// findTeamMates returns the ten players of the same region whose style is
// closest to the given player's, without the player.
function findTeamMates(player) {
  // TODO(L13-2): the first stage returns eleven players. How many of them are
  // left after the second?
  return [
    { $vectorSearch: { index: "style", path: "style", queryVector: player.style, numCandidates: 200, limit: 11 } },
    { $match: { region: player.region, _id: { $ne: player._id } } },
    { $limit: 10 },
  ];
}
