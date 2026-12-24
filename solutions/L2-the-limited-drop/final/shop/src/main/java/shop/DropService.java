// DropService sells a limited item: one per player, while stock lasts.
//
// You inherited this code. It worked in every test. At the first real drop,
// players were told that they had bought the dragon skin and never got it.
// The previous owner left a note:
//
//   "Checked the logic three times, it is correct. Must be the database."
//
// Your job is to fix this file until it meets the L2 SLOs.
// `quest check L2-2` builds, runs, and grades it. quest plays the players.
// Print your own messages with System.err.
//
// The drop is one document in studio.drops, and it is the truth about who
// got an item:
//
//   { _id: "dragon-skin", stock: 500, buyers: [ "p0000017", ... ] }
//
// Rules: do not change the studio package, the flag names, or that shape.
// Answer OK to a player who has the item, and REFUSED when it is sold out.
package shop;

import static com.mongodb.client.model.Filters.and;
import static com.mongodb.client.model.Filters.eq;
import static com.mongodb.client.model.Filters.gt;
import static com.mongodb.client.model.Filters.ne;
import static com.mongodb.client.model.Updates.combine;
import static com.mongodb.client.model.Updates.inc;
import static com.mongodb.client.model.Updates.push;

import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.result.UpdateResult;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class DropService {
    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);
        try (MongoClient client = MongoClients.create(flags.string("uri", "mongodb://localhost:27017"))) {
            MongoCollection<Document> drops = client.getDatabase("studio").getCollection("drops");
            Requests.serve(16, request -> claim(drops, request.getString("dropId"), request.getString("playerId")));
        }
    }

    // claim gives the player one item. Sixteen threads run it at once.
    static Answer claim(MongoCollection<Document> drops, String dropId, String playerId) {
        // The server checks the conditions and changes the document in one step.
        UpdateResult result = drops.updateOne(
                and(eq("_id", dropId), gt("stock", 0), ne("buyers", playerId)),
                combine(inc("stock", -1), push("buyers", playerId)));
        if (result.getModifiedCount() == 1) {
            return Answer.OK;
        }
        // Nothing changed: the player has one already, or the drop is sold out.
        // Neither is ever undone, so reading now is safe.
        boolean hasOne = drops.countDocuments(and(eq("_id", dropId), eq("buyers", playerId))) > 0;
        return hasOne ? Answer.OK : Answer.REFUSED;
    }
}
