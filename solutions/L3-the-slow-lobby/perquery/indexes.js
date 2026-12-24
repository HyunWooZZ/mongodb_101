db.rooms.createIndex({ region: 1, mode: 1, state: 1, createdAt: -1 });
db.rooms.createIndex({ region: 1, mode: 1, state: 1, createdAt: -1, rating: 1 });
db.rooms.createIndex({ hostId: 1, state: 1 });
db.rooms.createIndex({ state: 1, closedAt: 1 });
