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
import static com.mongodb.client.model.Updates.combine;
import static com.mongodb.client.model.Updates.inc;
import static com.mongodb.client.model.Updates.pushEach;

import com.mongodb.ErrorCategory;
import com.mongodb.MongoWriteException;
import com.mongodb.client.ClientSession;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.model.Indexes;
import com.mongodb.client.model.PushOptions;
import com.mongodb.client.model.Sorts;
import com.mongodb.client.model.UpdateOptions;
import java.util.List;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class BackpackService {
    static final int SCREEN_SIZE = 20;

    // Every item, for the count, and for screens beyond the first.
    private final MongoCollection<Document> items;
    // One small document per player: the newest items and how many there are.
    private final MongoCollection<Document> players;
    private final MongoClient client;

    BackpackService(MongoClient client, MongoDatabase db) {
        this.client = client;
        items = db.getCollection("items");
        items.createIndex(Indexes.compoundIndex(Indexes.ascending("playerId"), Indexes.descending("foundAt")));
        players = db.getCollection("players");
    }

    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            var service = new BackpackService(client, client.getDatabase(flags.string("db", "backpack")));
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

    // add stores the item, and keeps the player's document up to date. Both or
    // neither, in a transaction (L8): after a crash between the two, the count
    // would be wrong for good.
    Answer add(String playerId, Document item) {
        try (ClientSession session = client.startSession()) {
            return session.withTransaction(() -> add(session, playerId, item));
        } catch (MongoWriteException e) {
            // The game server asks again: the item is there, and counted.
            if (e.getError().getCategory() == ErrorCategory.DUPLICATE_KEY) {
                return Answer.OK;
            }
            throw e;
        }
    }

    private Answer add(ClientSession session, String playerId, Document item) {
        items.insertOne(session, new Document("_id", item.getString("itemId"))
                .append("playerId", playerId)
                .append("kind", item.getString("kind"))
                .append("foundAt", item.getDate("foundAt")));
        // Add, sort, and cut in one atomic step: the order in which items
        // arrive does not matter.
        var newestFirst = new PushOptions().sortDocument(Sorts.descending("foundAt")).slice(SCREEN_SIZE);
        players.updateOne(
                session,
                eq("_id", playerId),
                combine(pushEach("newest", List.of(item), newestFirst), inc("itemCount", 1)),
                new UpdateOptions().upsert(true));
        return Answer.OK;
    }

    List<String> newest(String playerId) {
        Document player = players.find(eq("_id", playerId)).first();
        if (player == null) {
            return List.of();
        }
        return player.getList("newest", Document.class).stream()
                .map(item -> item.getString("itemId"))
                .toList();
    }

    int count(String playerId) {
        Document player = players.find(eq("_id", playerId)).first();
        return player == null ? 0 : player.getInteger("itemCount");
    }
}
