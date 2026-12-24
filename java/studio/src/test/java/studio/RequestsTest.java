package studio;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.List;
import org.junit.jupiter.api.Test;

class RequestsTest {
    @Test
    void answersEveryRequestAndHidesTheId() throws Exception {
        String in = """
                {"id": "a", "n": 1}
                {"id": "b", "n": 2}
                {"id": "c", "n": 3}
                {"id": "d", "n": 4}
                """;
        var out = new ByteArrayOutputStream();
        Requests.serve(new ByteArrayInputStream(in.getBytes(StandardCharsets.UTF_8)), new PrintStream(out), 2,
                request -> {
                    assertEquals(1, request.size());
                    return switch (request.getInteger("n")) {
                        case 1 -> Requests.Answer.OK;
                        case 2 -> Requests.Answer.REFUSED;
                        case 4 -> Requests.Answer.of(List.of("x", "y"));
                        default -> throw new IllegalStateException("no answer");
                    };
                });
        List<String> lines = out.toString(StandardCharsets.UTF_8).lines().toList();
        assertEquals("mongo-quest: ready", lines.getFirst());
        assertEquals(
                List.of("mongo-quest: answer a ok", "mongo-quest: answer b refused", "mongo-quest: answer c error",
                        "mongo-quest: answer d ok {\"value\": [\"x\", \"y\"]}"),
                lines.stream().skip(1).sorted().toList());
    }
}
