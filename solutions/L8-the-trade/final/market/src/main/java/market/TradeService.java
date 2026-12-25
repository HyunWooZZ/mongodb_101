// TradeService moves gems from one player to another.
//
// You inherited this code. The economy team counts the gems in the game every
// night, and the number changes. "Rounding", said the previous owner, but
// gems are whole numbers.
//
// Your job is to fix this file until it meets the L8 SLOs.
// `quest check L8-2` builds, runs, and grades it. Print your own messages
// with System.err.
//
// A request: { tradeId: "trade-52-00017", from: "p0000001", to: "p0000002",
//              gems: 40 }
// Answer OK when the gems have moved, and REFUSED when the payer has too few.
// If the game server does not hear your answer, it sends the same trade
// again. The same trade gets the same answer, and moves gems once.
//
// Wallets are in studio.wallets: { _id: "p0000001", gems: 1000 }. You may use
// studio.trades for whatever you need; it is empty when the program starts.
// Rules: do not change the studio package, the flag names, or the wallets.
package market;

import static com.mongodb.client.model.Filters.and;
import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Filters.gte;
import static com.mongodb.client.model.Updates.inc;

import com.mongodb.client.ClientSession;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.result.UpdateResult;
import org.bson.Document;
import studio.Flags;
import studio.Mail;
import studio.Requests;
import studio.Requests.Answer;

public class TradeService {
    private final MongoClient client;
    private final MongoCollection<Document> wallets;
    private final MongoCollection<Document> trades;

    TradeService(MongoClient client) {
        this.client = client;
        MongoDatabase studio = client.getDatabase("studio");
        this.wallets = studio.getCollection("wallets");
        this.trades = studio.getCollection("trades");
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            var service = new TradeService(client);
            Requests.serve(16, request -> service.trade(
                    request.getString("tradeId"), request.getString("from"), request.getString("to"), request.getInteger("gems")));
        }
    }

    /** What one run of the transaction found or did. */
    private enum Outcome { DONE, DONE_BEFORE, REFUSED }

    Answer trade(String tradeId, String from, String to, int gems) {
        Outcome outcome;
        try (ClientSession session = client.startSession()) {
            // Runs again when another trade got in the way, so it does nothing
            // but database operations.
            outcome = session.withTransaction(() -> move(session, tradeId, from, to, gems));
        }
        if (outcome == Outcome.DONE) {
            Mail.send(tradeId);
        }
        return outcome == Outcome.REFUSED ? Answer.REFUSED : Answer.OK;
    }

    private Outcome move(ClientSession session, String tradeId, String from, String to, int gems) {
        Document earlier = trades.find(session, eq("_id", tradeId)).first();
        if (earlier != null) {
            return earlier.getBoolean("done") ? Outcome.DONE_BEFORE : Outcome.REFUSED;
        }
        UpdateResult paid = wallets.updateOne(session, and(eq("_id", from), gte("gems", gems)), inc("gems", -gems));
        boolean done = paid.getModifiedCount() == 1;
        if (done) {
            UpdateResult received = wallets.updateOne(session, eq("_id", to), inc("gems", gems));
            if (received.getMatchedCount() == 0) {
                // The gems would be gone. This ends the transaction.
                throw new IllegalStateException("there is no wallet " + to);
            }
        }
        // The answer is part of the transaction, so a repeated request gets
        // the same one.
        trades.insertOne(session, new Document("_id", tradeId).append("done", done));
        return done ? Outcome.DONE : Outcome.REFUSED;
    }
}
