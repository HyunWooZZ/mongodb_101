// FriendService tells the game who a player's friends are.
//
// You inherited this code. It is fast and correct on every ordinary evening.
// At the start of a season, when everybody opens the game at the same
// moment, the database refuses connections, and then nobody has friends.
//
// `quest check L21-2` starts four instances of this program, and quest plays
// the game servers. Print your own messages with System.err.
//
// Rules: do not change the studio package or the flag names.
package lobby;

import com.mongodb.ConnectionString;
import com.mongodb.MongoClientSettings;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class FriendService {
    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);

        // TODO(L21-2): how many connections may this program have, if there
        // are four of it and the server has other guests? And how many does
        // it need to answer everybody in time?
        MongoClientSettings settings = MongoClientSettings.builder()
                .applyConnectionString(new ConnectionString(flags.string("uri", "mongodb://localhost:30017")))
                .build();

        // Up to 100 requests at a time.
        Requests.serve(100, request -> friends(settings, request.getString("playerId")));
    }

    static Answer friends(MongoClientSettings settings, String playerId) {
        // TODO(L21-2): what does this line cost, and how often is it paid?
        try (MongoClient client = MongoClients.create(settings)) {
            MongoCollection<Document> friends = client.getDatabase("studio").getCollection("friends");
            Document found = friends.find(new Document("_id", playerId)).first();
            return found == null ? Answer.REFUSED : Answer.of(found.getList("friends", String.class));
        }
    }
}
