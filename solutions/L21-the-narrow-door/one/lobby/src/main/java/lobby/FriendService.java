// FriendService tells the game who a player's friends are.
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

        // As few as possible.
        MongoClientSettings settings = MongoClientSettings.builder()
                .applyConnectionString(new ConnectionString(flags.string("uri", "mongodb://localhost:30017")))
                .applyToConnectionPoolSettings(pool -> pool.maxSize(1))
                .build();

        // One client for the whole program: it holds the pool.
        try (MongoClient client = MongoClients.create(settings)) {
            MongoCollection<Document> friends = client.getDatabase("studio").getCollection("friends");
            Requests.serve(100, request -> friends(friends, request.getString("playerId")));
        }
    }

    static Answer friends(MongoCollection<Document> friends, String playerId) {
        Document found = friends.find(new Document("_id", playerId)).first();
        return found == null ? Answer.REFUSED : Answer.of(found.getList("friends", String.class));
    }
}
