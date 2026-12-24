// Fills studio.server_load, from which the operations team draws its graphs:
// one document per server and ten minutes.
//
//   { _id: { server: "s007", from: ISODate("2026-11-01T01:10:00Z") },
//     heartbeats: 20, players: 58.4 }
//
// heartbeats counts them, and players is their average. All servers have been
// running since the first heartbeat in the collection.
//
// You inherited this script. Last week a server was silent for half an hour.
// The graph drew a straight line across the gap, and nobody noticed.

// TODO(L12-3): a server sent nothing between 02:10 and 02:20. Which stage
// makes the document for that window?
db.heartbeats.aggregate([
  {
    $group: {
      _id: { server: "$server.id", from: { $dateTrunc: { date: "$at", unit: "minute", binSize: 10 } } },
      heartbeats: { $sum: 1 },
      players: { $avg: "$players" },
    },
  },
  { $out: "server_load" },
]);
