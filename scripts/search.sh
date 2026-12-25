#!/usr/bin/env bash
# The database half of L13's search lab: one mongod with access control, on
# localhost. mongot (scripts/mongot.sh) reads its changes and answers the
# search stages; mongod passes them on. mongot insists on logging in, which is
# why this is the only database of the lab with users so far.
#
#   search.sh <port>    mongod on <port>, and it expects mongot on <port> + 11
set -eu

port=$1
grpc=$((port + 11))
bind=${BIND_IP:-localhost} # dev-lab.sh needs every address in its container
mkdir -p /data/db/search
# Lab only: a real key file is random and secret.
printf 'questquestquestquest' >/data/db/keyfile
chmod 400 /data/db/keyfile
mongod --port "$port" --replSet search --dbpath /data/db/search --keyFile /data/db/keyfile --bind_ip "$bind" \
  --wiredTigerCacheSizeGB 0.25 \
  --setParameter "mongotHost=localhost:$grpc" --setParameter "searchIndexManagementHostAndPort=localhost:$grpc" \
  --setParameter skipAuthenticationToSearchIndexManagementServer=false --setParameter useGrpcForSearch=true \
  >/tmp/search.log 2>&1 &
deadline=$((SECONDS + 60))
until (: <"/dev/tcp/localhost/$port") 2>/dev/null; do
  [ $SECONDS -lt $deadline ] || { echo "nothing answers on port $port" >&2; exit 1; }
  sleep 0.2
done
# Without users, mongod lets localhost in to create the first one.
mongosh --quiet --port "$port" --eval "
  const admin = db.getSiblingDB('admin');
  let known = false;
  try { known = admin.auth('quest', 'quest').ok === 1 } catch (e) {}
  if (!known) {
    try { rs.initiate({ _id: 'search', members: [{ _id: 0, host: 'localhost:$port' }] }) } catch (e) {
      if (e.codeName !== 'AlreadyInitialized') throw e;
    }
    while (!db.hello().isWritablePrimary) sleep(100);
    admin.createUser({ user: 'quest', pwd: 'quest', roles: ['root'] });
    admin.auth('quest', 'quest');
    admin.createUser({ user: 'mongot', pwd: 'mongot', roles: ['searchCoordinator'] });
  }" >/dev/null
touch /tmp/search-ready
echo "the search database is ready"
wait
