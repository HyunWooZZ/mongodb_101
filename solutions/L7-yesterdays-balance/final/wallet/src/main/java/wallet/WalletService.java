// WalletService adds gold to wallets and shows balances.
//
// You inherited this code. The primary was busy, so the previous owner moved
// all reads to the secondaries. Since then, players finish a match, look at
// their gold, and see yesterday's balance.
//
// Your job is to fix this file until it meets the L7 SLOs, without moving the
// reads back to the primary. `quest check L7-2` builds, runs, and grades it.
// Print your own messages with System.err.
//
// The game sends two kinds of requests:
//   { op: "earn", playerId, gold }          after a match
//   { op: "balance", playerId, after }      right after the answer to "earn"
//
// Whatever value you answer to "earn" (Answer.of) comes back as "after" in
// that player's next request. It can be a document. Without a value there is
// no "after".
//
// A wallet is one document in studio.wallets: { _id: "p0000001", gold: 120 }.
// Rules: do not change the studio package, the flag names, or that shape.
package wallet;

import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Updates.inc;

import com.mongodb.ReadConcern;
import com.mongodb.ReadPreference;
import com.mongodb.client.ClientSession;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import org.bson.BsonTimestamp;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class WalletService {
    private final MongoClient client;
    private final MongoCollection<Document> wallets;

    WalletService(MongoClient client) {
        this.client = client;
        this.wallets = client.getDatabase("studio")
                .getCollection("wallets")
                .withReadPreference(ReadPreference.secondaryPreferred())
                // Together with majority writes (the default), a session
                // keeps its promise in a network partition, too.
                .withReadConcern(ReadConcern.MAJORITY);
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            var service = new WalletService(client);
            Requests.serve(16, request -> switch (request.getString("op")) {
                case "earn" -> service.earn(request.getString("playerId"), request.getInteger("gold"));
                case "balance" -> service.balance(request.getString("playerId"), request.get("after", Document.class));
                default -> Answer.REFUSED;
            });
        }
    }

    Answer earn(String playerId, int gold) {
        try (ClientSession session = client.startSession()) {
            wallets.updateOne(session, eq("_id", playerId), inc("gold", gold));
            // "Up to here": the player brings it along with the next request.
            return Answer.of(new Document("operationTime", session.getOperationTime())
                    .append("clusterTime", session.getClusterTime()));
        }
    }

    Answer balance(String playerId, Document after) {
        try (ClientSession session = client.startSession()) {
            if (after != null) {
                // A secondary that has not come this far yet waits before it
                // answers.
                session.advanceClusterTime(after.get("clusterTime", Document.class).toBsonDocument());
                session.advanceOperationTime(after.get("operationTime", BsonTimestamp.class));
            }
            Document wallet = wallets.find(session, eq("_id", playerId)).first();
            return Answer.of(wallet == null ? 0 : wallet.get("gold"));
        }
    }
}
