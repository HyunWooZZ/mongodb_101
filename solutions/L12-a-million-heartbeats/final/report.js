db.heartbeats.aggregate([
  {
    $group: {
      _id: { server: "$server.id", from: { $dateTrunc: { date: "$at", unit: "minute", binSize: 10 } } },
      heartbeats: { $sum: 1 },
      players: { $avg: "$players" },
    },
  },
  { $project: { _id: 0, server: "$_id.server", from: "$_id.from", heartbeats: 1, players: 1 } },
  // A document for every window without one, for each server, from the first
  // window of all to the last.
  { $densify: { field: "from", partitionByFields: ["server"], range: { step: 10, unit: "minute", bounds: "full" } } },
  {
    $project: {
      _id: { server: "$server", from: "$from" },
      heartbeats: { $ifNull: ["$heartbeats", 0] },
      players: 1, // unknown in a silent window, so it stays away
    },
  },
  { $out: "server_load" },
]);
