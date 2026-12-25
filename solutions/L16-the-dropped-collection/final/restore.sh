#!/usr/bin/env bash
# Rebuilds game.purchases as of the moment before the accident on a second
# mongod, and then adds what is missing to the running database.
set -eu

mkdir -p "$WORK/db" "$WORK/replay"
mongod --port "$SCRATCH_PORT" --dbpath "$WORK/db" --wiredTigerCacheSizeGB 0.25 --fork --logpath "$WORK/mongod.log" >/dev/null
trap 'mongod --dbpath "$WORK/db" --shutdown >/dev/null 2>&1 || true' EXIT

# The accident: the first update that set an amount to 0. No purchase is free.
accident=$(mongosh --quiet "$URI" --eval '
  const bad = db.getSiblingDB("local").oplog.rs
    .find({ ns: "game.purchases", op: "u", "o.diff.u.amount": 0 }).sort({ ts: -1 }).limit(1).toArray()[0];
  // Of the latest accident: the update ran right before the drop.
  const drop = db.getSiblingDB("local").oplog.rs
    .find({ ns: "game.$cmd", "o.drop": "purchases", ts: { $lt: bad.ts } }).sort({ ts: -1 }).limit(1).toArray()[0];
  const first = db.getSiblingDB("local").oplog.rs
    .find({ ns: "game.purchases", op: "u", "o.diff.u.amount": 0, ts: { $gt: drop ? drop.ts : Timestamp(0, 0) } })
    .sort({ ts: 1 }).limit(1).toArray()[0];
  const start = drop ? drop.ts : Timestamp(0, 0);
  print([first.ts.t, first.ts.i, start.t, start.i].join(" "))')
read -r t i from_t from_i <<<"$accident"
echo "the accident began at $(date -u -d "@$t" +%T) UTC (oplog $t:$i)"

# The oplog must reach back to the dump. If its oldest entry is younger, the
# writes in between are gone, and the result would look right and be wrong.
oldest=$(mongosh --quiet "$URI" --eval 'print(db.getSiblingDB("local").oplog.rs.find().sort({ $natural: 1 }).limit(1).toArray()[0].ts.t)')
dumped=$(find "$DUMP" -type f -printf '%T@\n' | sort -n | head -1 | cut -d. -f1)
if [ "$oldest" -gt "$dumped" ]; then
  echo "the oplog begins $((oldest - dumped)) s after the dump: this restore would have a gap" >&2
  exit 1
fi

mongorestore --quiet --port "$SCRATCH_PORT" --nsInclude game.purchases "$DUMP"
# All writes to the collection since it was last created. Those before the
# dump are applied again, which changes nothing.
mongodump --quiet --uri "$URI" --db local --collection oplog.rs --out "$WORK/oplog" \
  --query "{\"ns\": \"game.purchases\", \"ts\": {\"\$gt\": {\"\$timestamp\": {\"t\": $from_t, \"i\": $from_i}}}}"
mv "$WORK/oplog/local/oplog.rs.bson" "$WORK/replay/oplog.bson"
mongorestore --quiet --port "$SCRATCH_PORT" --oplogReplay --oplogLimit "$t:$i" "$WORK/replay"

# Look before you copy.
mongosh --quiet --port "$SCRATCH_PORT" game --eval '
  const zero = db.purchases.countDocuments({ amount: { $lte: 0 } });
  print(`rebuilt ${db.purchases.countDocuments()} purchases, ${zero} of them with a bad amount`);
  if (zero > 0) quit(1);'

# Without --drop: purchases made since the accident stay.
mongodump --quiet --port "$SCRATCH_PORT" --db game --collection purchases --archive |
  mongorestore --quiet --uri "$URI" --archive
