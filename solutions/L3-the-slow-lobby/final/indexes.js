// Both lobby lists: equality fields first, then the sort, then the range. The
// entries come out newest first, and the rating is checked on the index entry.
db.rooms.createIndex({ region: 1, mode: 1, state: 1, createdAt: -1, rating: 1 });

// A player hosts few rooms, so the state needs no field of its own here.
db.rooms.createIndex({ hostId: 1 });

// Only closed rooms are cleaned up, so only they are in this index.
db.rooms.createIndex({ closedAt: 1 }, { partialFilterExpression: { state: "closed" } });
