db.players.createSearchIndex("names", {
  mappings: { dynamic: false, fields: { name: { type: "string" } } },
});
// The region is part of the index, so that a search can be limited to it.
db.players.createSearchIndex("style", "vectorSearch", {
  fields: [
    { type: "vector", path: "style", numDimensions: 16, similarity: "cosine" },
    { type: "filter", path: "region" },
  ],
});
