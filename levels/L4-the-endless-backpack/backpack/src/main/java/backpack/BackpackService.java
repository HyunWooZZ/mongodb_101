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
import static com.mongodb.client.model.Updates.push;

import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.MongoDatabase;
import com.mongodb.client.model.UpdateOptions;
import java.util.Comparator;
import java.util.List;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class BackpackService {
    static final int SCREEN_SIZE = 20;

    private final MongoCollection<Document> players;

    BackpackService(MongoDatabase db) {
        players = db.getCollection("players");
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

    // add puts an item into the backpack:
    //   { itemId: "item-000017", kind: "sword", foundAt: <date> }
    // Items of one player can arrive out of order, on different threads.
    // quest sends every item once. At work a request can come again (L2, L6),
    // and this would store its item twice.
    Answer add(String playerId, Document item) {
        // TODO(L4-2): how large is this document for a player with 4,000
        // items? And how much of it does the screen below need?
        players.updateOne(eq("_id", playerId), push("items", item), new UpdateOptions().upsert(true));
        return Answer.OK;
    }

    // newest returns the IDs of the 20 items found last, newest first: what
    // the player sees after opening the backpack.
    List<String> newest(String playerId) {
        return items(playerId).stream()
                .sorted(Comparator.comparing((Document item) -> item.getDate("foundAt")).reversed())
                .limit(SCREEN_SIZE)
                .map(item -> item.getString("itemId"))
                .toList();
    }

    // count returns how many items the backpack holds.
    int count(String playerId) {
        return items(playerId).size();
    }

    private List<Document> items(String playerId) {
        Document player = players.find(eq("_id", playerId)).first();
        return player == null ? List.of() : player.getList("items", Document.class);
    }
}
