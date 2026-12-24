package studio;

/** The studio's mail service. A mail that is sent cannot be taken back. */
public final class Mail {
    static final String SENT = "mongo-quest: mail ";

    private Mail() {}

    /** Tells the players of a trade that it is done. */
    public static void send(String tradeId) {
        synchronized (System.out) {
            System.out.println(SENT + tradeId);
            System.out.flush();
        }
    }
}
