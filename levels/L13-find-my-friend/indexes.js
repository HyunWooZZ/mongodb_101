// The indexes for finding players, on studio.players of the search database:
//   { _id: "p0000042", name: "Kadramir", region: "asia",
//     style: [ 16 numbers that describe how the player plays ] }
//
// You inherited this file. The index on the name is an ordinary one, and the
// vector index knows only the vectors.
//
// `quest check L13-2` fills the collection, runs this file, waits until the
// search indexes are built, and then uses the pipelines in queries.js.

// TODO(L13-2): somebody types "kdaramir". What can this index do with that?
db.players.createIndex({ name: 1 });

// TODO(L13-2): this index finds the most similar players of the whole world.
// What does it have to know so that it can search one region only?
db.players.createSearchIndex("style", "vectorSearch", {
  fields: [{ type: "vector", path: "style", numDimensions: 16, similarity: "cosine" }],
});
