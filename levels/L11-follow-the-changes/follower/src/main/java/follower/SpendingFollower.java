// SpendingFollower keeps studio.spending up to date: what each player has
// bought, and for how much.
//
// You inherited this code. It follows the purchases with a change stream, so
// the shop does not have to know about it. Operations restarts the program
// now and then, and after every restart the numbers are a little too low.
//
// Your job is to fix this file until it meets the L11 SLOs.
// `quest check L11-2` builds, runs, and grades it, and crashes it on the way.
// Print your own messages with System.err.
//
// A purchase, inserted by the shop into studio.purchases:
//   { _id: "buy-6f-000017", playerId: "p0000042", itemId: "gem_100",
//     amount: 1200 }
// What you keep, in studio.spending:
//   { _id: "p0000042", purchases: 3, spent: 7470 }
// "spent" is in euro cents. Exchange.toEuroCents converts an amount; it asks
// another team's program, so every call takes a few milliseconds.
// You may store whatever you need in studio.progress. All three collections
// are empty when the program starts for the first time.
//
// Rules: do not change the studio package, the flag names, or these shapes.
// Do not read studio.purchases itself: it will be too large for that.
package follower;

import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Updates.combine;
import static com.mongodb.client.model.Updates.inc;

import com.mongodb.client.MongoChangeStreamCursor;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.model.Aggregates;
import com.mongodb.client.model.UpdateOptions;
import com.mongodb.client.model.changestream.ChangeStreamDocument;
import java.util.List;
import org.bson.Document;
import studio.Exchange;
import studio.Flags;
import studio.Worker;

public class SpendingFollower {
    private final MongoCollection<Document> purchases;
    private final MongoCollection<Document> spending;

    SpendingFollower(MongoDatabase studio) {
        purchases = studio.getCollection("purchases");
        spending = studio.getCollection("spending");
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            new SpendingFollower(client.getDatabase("studio")).follow();
        }
    }

    void follow() throws InterruptedException {
        // TODO(L11-2): the program was down for a second. Where does this
        // stream begin, and what about the purchases of that second?
        try (MongoChangeStreamCursor<ChangeStreamDocument<Document>> changes = purchases
                .watch(List.of(Aggregates.match(eq("operationType", "insert"))))
                .cursor()) {
            Worker worker = Worker.start();
            while (!worker.stopped()) {
                // null when nothing new has arrived for a moment
                ChangeStreamDocument<Document> change = changes.tryNext();
                if (change != null) {
                    count(change.getFullDocument());
                }
            }
        }
    }

    // count adds one purchase to its player's row.
    private void count(Document purchase) throws InterruptedException {
        long cents = Exchange.toEuroCents(purchase.getLong("amount"));
        // TODO(L11-2): the program can die right before this line, and right
        // after it. How will the next start know which of the two it was?
        spending.updateOne(
                eq("_id", purchase.getString("playerId")),
                combine(inc("purchases", 1L), inc("spent", cents)),
                new UpdateOptions().upsert(true));
    }
}
