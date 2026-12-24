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

import com.mongodb.ConnectionString;
import com.mongodb.MongoClientSettings;
import com.mongodb.WriteConcern;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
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
        MongoClientSettings settings = MongoClientSettings.builder()
                .applyConnectionString(new ConnectionString(flags.string("uri", "mongodb://localhost:27017")))
                .writeConcern(WriteConcern.MAJORITY)
                .retryWrites(true)
                .build();

        try (MongoClient client = MongoClients.create(settings)) {
            MongoCollection<Document> payments = client.getDatabase("studio").getCollection("payments");
            Requests.serve(16, request -> store(payments, request));
        }
    }

    // store saves one payment. Answering OK is a promise to the game server.
    static Answer store(MongoCollection<Document> payments, Document payment) {
        // TODO(L6-2): the connection breaks after the server stored this
        // payment and before you hear about it. What happens when the game
        // server asks again?
        payments.insertOne(payment);
        return Answer.OK;
    }
}
