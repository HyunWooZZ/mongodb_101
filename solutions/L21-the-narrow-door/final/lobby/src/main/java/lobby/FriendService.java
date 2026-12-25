// FriendService tells the game who a player's friends are.
package lobby;

import com.mongodb.ConnectionString;
import com.mongodb.MongoClientSettings;
import com.mongodb.client.MongoClient;
import com.mongodb.client.MongoClients;
import com.mongodb.client.MongoCollection;
import java.util.concurrent.TimeUnit;
import org.bson.Document;
import studio.Flags;
import studio.Requests;
import studio.Requests.Answer;

public class FriendService {
    public static void main(String[] args) throws Exception {
        Flags flags = Flags.parse(args);

        // Needed: 2,000 reads of 50 ms are 100 seconds of work. To finish them
        // in 5 seconds, 20 connections have to be busy all the time: 5 for each
        // of the 4 instances, and twice that to be safe.
        // Allowed: 125 of the server's 150, of which 25 are not ours. That
        // leaves 25 for each instance, and 2 of those only watch the server.
        // So at most 23. Whoever finds the pool empty waits.
        MongoClientSettings settings = MongoClientSettings.builder()
                .applyConnectionString(new ConnectionString(flags.string("uri", "mongodb://localhost:30017")))
                .applicationName("friends") // to be found in $currentOp and in the log
                .applyToConnectionPoolSettings(pool -> pool.maxSize(10).maxWaitTime(10, TimeUnit.SECONDS))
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
