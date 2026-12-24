db.rooms.createIndex({ region: 1, mode: 1, state: 1, rating: 1, createdAt: -1 });
db.rooms.createIndex({ hostId: 1 });
db.rooms.createIndex({ closedAt: 1 }, { partialFilterExpression: { state: "closed" } });
