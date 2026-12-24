// Forms the replica set "studio" from the lab's three members, once. Run it
// again at any time: an existing replica set is left as it is.
//   mongosh --port 27017 scripts/initiate.js
// FIRST_PORT is the first member's port, if it is not 27017.
const first = Number(process.env.FIRST_PORT || 27017);
try {
  rs.status();
} catch (e) {
  if (e.codeName !== "NotYetInitialized") throw e;
  rs.initiate({
    _id: "studio",
    members: [0, 1, 2].map((i) => ({ _id: i, host: `localhost:${first + i}` })),
  });
}

const deadline = Date.now() + 60_000;
for (;;) {
  const states = rs.status().members.map((m) => m.stateStr).sort().join();
  if (states === "PRIMARY,SECONDARY,SECONDARY") break;
  if (Date.now() > deadline) {
    print(`the replica set is not ready after a minute: ${states}`);
    quit(1);
  }
  sleep(250);
}
print("replica set studio is ready");
