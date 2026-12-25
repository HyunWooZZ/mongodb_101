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

import static com.mongodb.client.model.Filters.and;
import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Filters.in;
import static com.mongodb.client.model.Updates.combine;
import static com.mongodb.client.model.Updates.inc;
import static com.mongodb.client.model.Updates.set;

import com.mongodb.client.ChangeStreamIterable;
import com.mongodb.client.ClientSession;
import com.mongodb.client.MongoChangeStreamCursor;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.model.Aggregates;
import com.mongodb.client.model.UpdateOneModel;
import com.mongodb.client.model.UpdateOptions;
import com.mongodb.client.model.WriteModel;
import com.mongodb.client.model.changestream.ChangeStreamDocument;
import com.mongodb.client.model.changestream.OperationType;
import com.mongodb.client.result.UpdateResult;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import org.bson.BsonDocument;
import org.bson.BsonTimestamp;
import org.bson.Document;
import studio.Exchange;
import studio.Flags;
import studio.Worker;

public class SpendingFollower {
    private static final UpdateOptions UPSERT = new UpdateOptions().upsert(true);
    private static final int BATCH_SIZE = 100;
    // How often a quiet stream saves its place.
    private static final Duration QUIET = Duration.ofSeconds(10);

    private final MongoClient client;
    private final MongoCollection<Document> purchases;
    private final MongoCollection<Document> spending;
    // One document: the resume token of the last change that is counted, or
    // the time of the first start if none is.
    private final MongoCollection<Document> progress;
    // The token that is stored now, null before the first one.
    private BsonDocument stored;

    SpendingFollower(MongoClient client) {
        this.client = client;
        MongoDatabase studio = client.getDatabase("studio");
        purchases = studio.getCollection("purchases");
        spending = studio.getCollection("spending");
        progress = studio.getCollection("progress");
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            new SpendingFollower(client).follow();
        }
    }

    void follow() throws InterruptedException {
        ChangeStreamIterable<Document> stream =
                purchases.watch(List.of(Aggregates.match(in("operationType", "insert", "invalidate"))));
        Document saved = progress.find(eq("_id", "spending")).first();
        if (saved == null) {
            saved = begin();
        }
        if (saved.containsKey("token")) {
            stored = saved.get("token", Document.class).toBsonDocument();
            stream.resumeAfter(stored);
        } else {
            stream.startAtOperationTime(saved.get("startAt", BsonTimestamp.class));
        }
        try (MongoChangeStreamCursor<ChangeStreamDocument<Document>> changes = stream.cursor()) {
            Worker worker = Worker.start();
            List<WriteModel<Document>> batch = new ArrayList<>();
            BsonDocument token = null;
            Instant savedAt = Instant.now();
            while (!worker.stopped()) {
                ChangeStreamDocument<Document> change = changes.tryNext();
                if (change != null) {
                    // Somebody dropped or renamed the collection. The stream
                    // is over, and only a person can say what comes next.
                    if (change.getOperationType() == OperationType.INVALIDATE) {
                        throw new IllegalStateException("studio.purchases was dropped or renamed");
                    }
                    batch.add(count(change.getFullDocument()));
                    token = change.getResumeToken();
                }
                if (!batch.isEmpty() && (change == null || batch.size() == BATCH_SIZE)) {
                    save(batch, token);
                    batch.clear();
                    savedAt = Instant.now();
                } else if (batch.isEmpty() && savedAt.plus(QUIET).isBefore(Instant.now())) {
                    // Nothing to count, but the oplog moves on. Without this,
                    // our place would be forgotten after a quiet week.
                    if (changes.getResumeToken() != null) {
                        save(List.of(), changes.getResumeToken());
                    }
                    savedAt = Instant.now();
                }
            }
        }
    }

    // begin remembers when the very first start was. A resume token does not
    // exist before the first change, but the server's time does. Without this,
    // a crash before the first batch is saved would begin at a later "now".
    private Document begin() {
        try (ClientSession session = client.startSession()) {
            progress.find(session, eq("_id", "spending")).first();
            Document start = new Document("_id", "spending").append("startAt", session.getOperationTime());
            progress.insertOne(start);
            return start;
        }
    }

    private WriteModel<Document> count(Document purchase) throws InterruptedException {
        long cents = Exchange.toEuroCents(purchase.getLong("amount"));
        return new UpdateOneModel<>(
                eq("_id", purchase.getString("playerId")),
                combine(inc("purchases", 1L), inc("spent", cents)),
                UPSERT);
    }

    // save stores the totals and our place in the stream together. After a
    // crash either both are there, or the batch comes again.
    //
    // It moves on only from the place where we were. If another copy of this
    // program has moved it (a deployment starts the new one before it stops
    // the old one), nothing is counted twice, and one of the two ends.
    private void save(List<WriteModel<Document>> batch, BsonDocument token) {
        try (ClientSession session = client.startSession()) {
            session.withTransaction(() -> {
                UpdateResult moved = progress.updateOne(
                        session, and(eq("_id", "spending"), eq("token", stored)), set("token", token));
                if (moved.getMatchedCount() == 0) {
                    throw new IllegalStateException("another copy of this program is running");
                }
                return batch.isEmpty() ? null : spending.bulkWrite(session, batch);
            });
        }
        stored = token;
    }
}
