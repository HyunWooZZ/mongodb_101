// BackpackService keeps the items that players collect.
//
// You inherited this code. "Everything about a player in one document" was
// the plan, and for most players it is a good one. Then the first players
// passed a few thousand items, and opening their backpacks took seconds.
//
// Your job is to change how items are stored until it meets the L4 SLOs. The
// schema is yours: collections, fields, and indexes. quest looks only at your
// answers, and at how large your documents are and how many are read.
// `quest check L4-2` builds, runs, and grades the program; the database is
// empty when it starts. Print your own messages with System.err.
//
// Rules: do not change the studio package or the flag names. Keep everything
// in the given database.
package backpack;

import static com.mongodb.client.model.Filters.eq;

import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.model.Indexes;
import com.mongodb.client.model.Sorts;
import java.util.ArrayList;
import java.util.List;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class BackpackService {
    static final int SCREEN_SIZE = 20;

    private final MongoCollection<Document> items;

    BackpackService(MongoDatabase db) {
        items = db.getCollection("items");
        items.createIndex(Indexes.compoundIndex(Indexes.ascending("playerId"), Indexes.descending("foundAt")));
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            var service = new BackpackService(client.getDatabase(flags.string("db", "backpack")));
            Requests.serve(16, request -> {
                String player = request.getString("playerId");
                return switch (request.getString("op")) {
                    case "add" -> service.add(player, request.get("item", Document.class));
                    case "open" -> Answer.of(service.newest(player));
                    case "count" -> Answer.of(service.count(player));
                    default -> Answer.REFUSED;
                };
            });
        }
    }

    Answer add(String playerId, Document item) {
        items.insertOne(new Document("_id", item.getString("itemId"))
                .append("playerId", playerId)
                .append("kind", item.getString("kind"))
                .append("foundAt", item.getDate("foundAt")));
        return Answer.OK;
    }

    List<String> newest(String playerId) {
        return items.find(eq("playerId", playerId))
                .sort(Sorts.descending("foundAt"))
                .limit(SCREEN_SIZE)
                .map(item -> item.getString("_id"))
                .into(new ArrayList<>());
    }

    int count(String playerId) {
        return (int) items.countDocuments(eq("playerId", playerId));
    }
}
