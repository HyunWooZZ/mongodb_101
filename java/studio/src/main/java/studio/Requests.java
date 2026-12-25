package studio;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Semaphore;
import org.bson.Document;

/**
 * The game servers' requests, as your program sees them.
 *
 * <p>quest plays the game servers: it writes one JSON object per line to your
 * program's standard input and reads your answers from its standard output.
 * It writes down every answer, and later compares them with the database. So
 * an answer is a promise.
 */
public final class Requests {
    static final String READY = "mongo-quest: ready";
    static final String ANSWER = "mongo-quest: answer ";

    /** What the game server is told. If the handler throws, it is told "error", and you see why. */
    public static final class Answer {
        /** Done, and it stays done. */
        public static final Answer OK = new Answer("ok");
        /** Not done, and asking again will not help. */
        public static final Answer REFUSED = new Answer("refused");

        private final String text;

        private Answer(String text) {
            this.text = text;
        }

        /** Done, and this is what the game server asked for: text, a number, a list, or a document. */
        public static Answer of(Object value) {
            return new Answer("ok " + new Document("value", value).toJson());
        }
    }

    /** Handles one request. Called from several threads at once. */
    @FunctionalInterface
    public interface Handler {
        Answer handle(Document request) throws Exception;
    }

    private static final Set<Class<?>> seen = ConcurrentHashMap.newKeySet();

    private Requests() {}

    /**
     * Answers requests with the handler, at most {@code threads} at a time,
     * until the game servers stop. Set up your client before you call this:
     * the game starts when you do.
     */
    public static void serve(int threads, Handler handler) throws IOException, InterruptedException {
        serve(System.in, System.out, threads, handler);
    }

    static void serve(InputStream in, PrintStream out, int threads, Handler handler)
            throws IOException, InterruptedException {
        say(out, READY);
        // The semaphore makes the game servers wait when every thread is
        // busy, instead of queueing requests without a limit.
        Semaphore free = new Semaphore(threads);
        try (ExecutorService pool = Executors.newFixedThreadPool(threads);
                BufferedReader lines = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8))) {
            for (String line = lines.readLine(); line != null; line = lines.readLine()) {
                Document request = Document.parse(line);
                String id = (String) request.remove("id");
                free.acquire();
                pool.execute(() -> {
                    try {
                        say(out, ANSWER + id + " " + answer(handler, request));
                    } finally {
                        free.release();
                    }
                });
            }
        } // closing the pool waits for the requests in progress
    }

    private static String answer(Handler handler, Document request) {
        try {
            return handler.handle(request).text;
        } catch (Exception e) {
            // Each kind once: in a failover hundreds of requests fail alike.
            if (seen.add(e.getClass())) {
                System.err.println("answered with \"error\" (this kind is printed once): " + e);
            }
            return "error";
        }
    }

    // One println per message, so that lines of different threads do not mix.
    private static void say(PrintStream out, String line) {
        synchronized (out) {
            out.println(line);
            out.flush();
        }
    }
}
