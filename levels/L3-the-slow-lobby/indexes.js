// The indexes of the lobby's collection, studio.rooms.
//
// You inherited this file. The previous owner's idea: every field that a
// query mentions gets an index, "then MongoDB can pick the best one".
//
// Your job is to fix it until it meets the L3 SLOs. The queries are in
// queries.json next to this file, and `quest check L3-2` shows how the server
// runs each of them. The collection starts without indexes on every check.
//
// A room:
//   { _id: 17, region: "asia", mode: "race", state: "open", rating: 1523,
//     hostId: "p0000042", createdAt: ISODate("2026-11-20T18:00:00Z") }
// Closed rooms also have closedAt.

// TODO(L3-2): take one query. In which order does it use its fields, and how
// many index entries does the server read before it has 20 rooms?
db.rooms.createIndex({ region: 1 });
db.rooms.createIndex({ mode: 1 });
db.rooms.createIndex({ state: 1 });
db.rooms.createIndex({ rating: 1 });
db.rooms.createIndex({ createdAt: 1 });
db.rooms.createIndex({ hostId: 1 });
db.rooms.createIndex({ closedAt: 1 });
