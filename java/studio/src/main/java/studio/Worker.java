package studio;

import java.io.IOException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * A program that works on its own instead of answering requests.
 *
 * <p>Call {@link #start()} when your program is ready: the game begins then.
 * Work until {@link #stopped()} says that the evening is over.
 */
public final class Worker {
    private final CountDownLatch stop = new CountDownLatch(1);

    private Worker() {}

    /** Tells quest that the program is ready, and starts to listen for the end. */
    public static Worker start() {
        Worker worker = new Worker();
        // quest closes standard input at the end.
        Thread.ofPlatform().daemon().start(() -> {
            try {
                while (System.in.read() >= 0) {
                    // nothing to read: a worker gets no requests
                }
            } catch (IOException e) {
                // the end, too
            }
            worker.stop.countDown();
        });
        System.out.println(Requests.READY);
        System.out.flush();
        return worker;
    }

    /** Whether the program should end now. */
    public boolean stopped() {
        return stop.getCount() == 0;
    }

    /** Waits for the time given, or until the program should end. */
    public boolean pause(long millis) throws InterruptedException {
        return stop.await(millis, TimeUnit.MILLISECONDS);
    }
}
