package studio;

/** The studio's exchange service: another team's program, so every call takes a moment. */
public final class Exchange {
    private static final long MILLIS_PER_CALL = 5;

    private Exchange() {}

    /** Converts an amount in the shop's currency into euro cents. */
    public static long toEuroCents(long amount) throws InterruptedException {
        Thread.sleep(MILLIS_PER_CALL);
        return amount * 9 / 10;
    }
}
