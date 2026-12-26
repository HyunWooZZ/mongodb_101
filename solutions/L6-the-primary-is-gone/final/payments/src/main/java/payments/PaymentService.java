// PaymentService stores the shop's payments in MongoDB.
//
// You inherited this code. After last month's failover, players had paid for
// items that nobody could find in the database, and others had paid twice.
// The previous owner left a note:
//
//   "Turned the safety settings down, the shop has to be fast. If the
//    database hiccups, the game server asks again anyway."
//
// Your job is to fix this file until it meets the L6 SLOs.
// You do not need to run it yourself: `quest check L6-2` builds, runs, and
// grades it. quest plays the game servers. When a payment is answered with an
// error, or not at all, they send the same payment again, with the same
// paymentId. Print your own messages with System.err.
//
// Rules: do not change the studio package or the flag names. Each payment is
// one document in studio.payments with its paymentId.
package payments;

import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Updates.combine;
import static com.mongodb.client.model.Updates.setOnInsert;

import com.mongodb.ConnectionString;
import com.mongodb.MongoClientSettings;
import com.mongodb.WriteConcern;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.model.UpdateOptions;
import java.util.concurrent.TimeUnit;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class PaymentService {
    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);

        // Confirmed means that a majority of the members has the payment, so
        // that every possible new primary has it too. The driver repeats a
        // write once when the primary disappears.
        //
        // Without a majority it would wait for ever, and soon all threads
        // would. After 10 seconds it gives up and the game server hears
        // "error". That means "unknown": the payment may well be stored.
        MongoClientSettings settings = MongoClientSettings.builder()
                .applyConnectionString(new ConnectionString(flags.string("uri", "mongodb://localhost:27017")))
                .writeConcern(WriteConcern.MAJORITY.withWTimeout(10, TimeUnit.SECONDS))
                .retryWrites(true)
                .build();

        try (MongoClient client = MongoClients.create(settings)) {
            MongoCollection<Document> payments = client.getDatabase("studio").getCollection("payments");
            Requests.serve(16, request -> store(payments, request));
        }
    }

    // store saves one payment. Answering OK is a promise to the game server.
    static Answer store(MongoCollection<Document> payments, Document payment) {
        // The payment ID as _id: a payment can exist only once. When the game
        // server did not hear our first answer, it is there already, and
        // nothing changes.
        //
        // Not insertOne: asked again, it fails with "duplicate key", and the
        // driver does not say when the 10 seconds were over before a majority
        // had the payment. This waits for the majority in both cases, and
        // throws when it gives up.
        String paymentId = payment.getString("paymentId");
        payments.updateOne(
                eq("_id", paymentId),
                combine(
                        setOnInsert("paymentId", paymentId),
                        setOnInsert("playerId", payment.getString("playerId")),
                        setOnInsert("itemId", payment.getString("itemId")),
                        setOnInsert("amount", payment.get("amount"))),
                new UpdateOptions().upsert(true));
        return Answer.OK;
    }
}
