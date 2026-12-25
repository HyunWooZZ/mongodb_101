#!/usr/bin/env bash
# Runs Act 3's sharded cluster in one container: two shards and a mongos, on
# localhost. The first shard is also the config server (a config shard, since
# MongoDB 8.0), and each shard has one member: Act 3 is about where data
# lives, not about elections. It listens on localhost only, unless BIND_IP
# says otherwise (scripts/dev-lab.sh).
#
#   sharded.sh <port>    mongos on <port>, the shards on the two ports after it
#
# It says "sharded cluster is ready" when it is. The lab's settings differ
# from production in two ways, so that quests take seconds and not minutes:
# chunks are 1 MB instead of 128 MB, and resharding may take less than the
# usual minimum of 5 minutes. And nobody has to log in, and a shard with one
# member is gone when that member is: do not copy that either.
set -eu

port=$1
a=$((port + 1)) b=$((port + 2))
bind=${BIND_IP:-localhost}
mkdir -p /data/db/shard-a /data/db/shard-b

wait_for() {
  local deadline=$((SECONDS + 60))
  until (: <"/dev/tcp/localhost/$1") 2>/dev/null; do
    [ $SECONDS -lt $deadline ] || { echo "nothing answers on port $1" >&2; exit 1; }
    sleep 0.2
  done
}

mongod --configsvr --replSet shard-a --port "$a" --dbpath /data/db/shard-a --wiredTigerCacheSizeGB 0.25 --bind_ip "$bind" \
  --setParameter reshardingMinimumOperationDurationMillis=0 \
  --setParameter reshardingDelayBeforeRemainingOperationTimeQueryMillis=2000 >/tmp/shard-a.log 2>&1 &
mongod --shardsvr --replSet shard-b --port "$b" --dbpath /data/db/shard-b --wiredTigerCacheSizeGB 0.25 --bind_ip "$bind" \
  >/tmp/shard-b.log 2>&1 &
wait_for "$a"
wait_for "$b"
initiate='try { rs.status() } catch (e) { if (e.codeName !== "NotYetInitialized") throw e; rs.initiate(CONFIG) }'
mongosh --quiet --port "$a" --eval "${initiate/CONFIG/{_id: \"shard-a\", configsvr: true, members: [{_id: 0, host: \"localhost:$a\"\}]\}}" >/dev/null
mongosh --quiet --port "$b" --eval "${initiate/CONFIG/{_id: \"shard-b\", members: [{_id: 0, host: \"localhost:$b\"\}]\}}" >/dev/null
mongos --configdb "shard-a/localhost:$a" --port "$port" --bind_ip "$bind" >/tmp/mongos.log 2>&1 &
wait_for "$port"
mongosh --quiet --port "$port" --eval "
  const shards = db.adminCommand({ listShards: 1 }).shards.map(s => s._id);
  if (!shards.includes('config')) db.adminCommand({ transitionFromDedicatedConfigServer: 1 });
  if (!shards.includes('shard-b')) db.adminCommand({ addShard: 'shard-b/localhost:$b' });
  db.getSiblingDB('config').settings.updateOne({ _id: 'chunksize' }, { \$set: { value: 1 } }, { upsert: true });
" >/dev/null
touch /tmp/sharded-ready
echo "sharded cluster is ready"
wait
