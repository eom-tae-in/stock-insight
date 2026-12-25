package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;

import com.networknt.schema.InputFormat;
import com.networknt.schema.SchemaRegistry;
import com.networknt.schema.SpecificationVersion;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.amqp.core.AmqpAdmin;
import org.springframework.amqp.core.Binding;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.core.Queue;
import org.springframework.amqp.rabbit.core.RabbitTemplate;
import org.springframework.beans.factory.annotation.Autowired;
import org.testcontainers.rabbitmq.RabbitMQContainer;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 이벤트를 빠짐없이 보내고, 놓친 것은 구독 비교로 맞출 수 있는지 본다. */
class EventTest extends ServiceTest {
    private static final Duration WAIT = Duration.ofSeconds(60);

    @Autowired
    private RabbitTemplate rabbit;

    @Autowired
    private AmqpAdmin admin;

    @Autowired
    private RabbitMQContainer rabbitmq;

    private String queue;

    /** 앞의 검사가 남긴 이벤트를 다 보낸 뒤 시작한다. */
    @BeforeEach
    void listen() {
        awaitSent();
        queue = "test-" + UUID.randomUUID();
        admin.declareQueue(new Queue(queue));
        for (String type : List.of("subscription.changed", "series.viewed")) {
            admin.declareBinding(new Binding(queue, Binding.DestinationType.QUEUE, "analysis.events", type, null));
        }
    }

    @AfterEach
    void stopListening() {
        admin.deleteQueue(queue);
    }

    @Test
    void savingAndDeletingAreAnnouncedInTheContractsShape() throws Exception {
        String cardId = saved("KEYWORDS", CHIPS, NVDA);
        send("DELETE", "/api/v1/cards/" + cardId, null);
        send("POST", "/api/v1/series-views", "{\"series_keys\":[\"" + NVDA + "\"]}");
        awaitSent();

        List<JsonNode> events = receive();
        assertThat(events).extracting(event -> event.get("type").asString())
                .containsExactly(
                        "subscription.changed", "subscription.changed",
                        "subscription.changed", "subscription.changed", "series.viewed");
        assertThat(changes(events.subList(0, 4), cardId)).containsExactly(
                CHIPS + " ACTIVE 1", NVDA + " ACTIVE 1", CHIPS + " INACTIVE 2", NVDA + " INACTIVE 2");
        for (JsonNode event : events) {
            assertMatchesSchema(event);
            assertThat(event.toString()).doesNotContain(userId.toString());
        }
    }

    @Test
    void eventsCarryTheTraceOfTheRequest() {
        saved("KEYWORDS", CHIPS, null);
        awaitSent();
        Message message = rabbit.receive(queue, 5000);
        assertThat(message.getMessageProperties().<String>getHeader("traceparent"))
                .matches("00-" + TRACE_ID + "-[0-9a-f]{16}-01");
    }

    @Test
    void rejectedCardsAreNotAnnounced() {
        saved("KEYWORDS", CHIPS, null);
        save("KEYWORDS", CHIPS, null);
        awaitSent();
        assertThat(receive()).hasSize(1);
    }

    @Test
    void nothingIsLostWhileRabbitIsDown() throws Exception {
        String before = saved("KEYWORDS", CHIPS, null);
        awaitSent();
        rabbit("stop_app");
        String during;
        try {
            during = saved("STOCKS", null, NVDA);
            send("DELETE", "/api/v1/cards/" + before, null);
            Thread.sleep(3000); // 보내기를 몇 번 실패하게 둔다
            assertThat(waiting()).isEqualTo(2);
        } finally {
            rabbit("start_app");
        }
        awaitSent();
        List<JsonNode> events = receive();
        assertThat(changes(events, before)).containsExactly(CHIPS + " ACTIVE 1", CHIPS + " INACTIVE 2");
        assertThat(changes(events, during)).containsExactly(NVDA + " ACTIVE 1");
    }

    @Test
    void resentEventsKeepTheirNumber() {
        String cardId = saved("STOCKS", null, NVDA);
        awaitSent();
        // 보낸 뒤 적기 전에 멈춘 것과 같다.
        jdbc.update("update outbox set published_at = null where data->>'subscription_id' = ?", cardId);
        awaitSent();
        List<JsonNode> events = receive();
        assertThat(events).hasSize(2);
        assertThat(events.get(0)).isEqualTo(events.get(1));
    }

    @Test
    void collectorsCanCompareSubscriptions() {
        jdbc.update("delete from cards");
        String mine = saved("KEYWORDS", CHIPS, NVDA);
        String single = saved("STOCKS", null, NVDA);
        send("PATCH", "/api/v1/cards/" + single, "{\"counterpart_series_key\":\"" + CHIPS + "\",\"keyword_label\":\"a\"}");
        saveAs(UUID.randomUUID(), "KEYWORDS", CHIPS, null);
        saved("STOCKS", null, SAMSUNG);

        Instant before = Instant.now();
        assertThat(internal("subscription-counts?owner=trend-data").get("items").toString())
                .isEqualTo("[{\"series_key\":\"" + CHIPS + "\",\"active_count\":3}]");
        JsonNode first = internal("subscription-counts?owner=market-data&limit=1");
        assertThat(first.get("items").toString()).isEqualTo("[{\"series_key\":\"KR|005930\",\"active_count\":1}]");
        assertThat(Instant.parse(first.get("as_of").asString())).isBetween(before.minusMillis(1), Instant.now());
        JsonNode last = internal("subscription-counts?owner=market-data&limit=1&cursor="
                + first.get("next_cursor").asString());
        assertThat(last.get("items").toString()).isEqualTo("[{\"series_key\":\"US|NVDA\",\"active_count\":2}]");
        assertThat(last.get("next_cursor").isNull()).isTrue();

        List<String> subscriptions = new ArrayList<>();
        internal("subscriptions?series_key=" + NVDA).get("items").forEach(item ->
                subscriptions.add(item.get("subscription_id").asString() + " " + item.get("version").asInt()));
        assertThat(subscriptions).containsExactlyInAnyOrder(mine + " 1", single + " 2");
        assertThat(internal("subscriptions?series_key=US|SPY").get("items")).isEmpty();

        String token = SERVICES.serviceToken("market-data");
        for (String broken : List.of("subscription-counts", "subscription-counts?owner=insight",
                "subscription-counts?owner=market-data&limit=5001", "subscriptions", "subscriptions?series_key=NVDA")) {
            assertThat(sendAs(token, "GET", "/api/v1/internal/" + broken, null).status()).as(broken).isEqualTo(400);
        }
    }

    private JsonNode internal(String path) {
        Reply reply = sendAs(SERVICES.serviceToken("market-data"), "GET", "/api/v1/internal/" + path, null);
        assertThat(reply.status()).isEqualTo(200);
        return reply.body();
    }

    private int waiting() {
        return jdbc.queryForObject("select count(*) from outbox where published_at is null", Integer.class);
    }

    private void awaitSent() {
        await().atMost(WAIT).until(() -> waiting() == 0);
    }

    private void rabbit(String command) throws IOException, InterruptedException {
        var result = rabbitmq.execInContainer("rabbitmqctl", command);
        assertThat(result.getExitCode()).as(result.getStderr()).isZero();
    }

    private List<JsonNode> receive() {
        List<JsonNode> events = new ArrayList<>();
        for (Message message = rabbit.receive(queue, 500); message != null; message = rabbit.receive(queue, 500)) {
            events.add(new JsonMapper().readTree(message.getBody()));
        }
        return events;
    }

    private static List<String> changes(List<JsonNode> events, String cardId) {
        return events.stream()
                .map(event -> event.get("data"))
                .filter(data -> data.get("subscription_id").asString().equals(cardId))
                .map(data -> data.get("series_key").asString() + " " + data.get("state").asString() + " "
                        + data.get("version").asInt())
                .toList();
    }

    private static void assertMatchesSchema(JsonNode event) throws IOException {
        String name = "analysis/events/" + event.get("type").asString() + ".schema.json";
        // $id가 상대 주소라 기준 주소를 붙인다.
        String schema = Files.readString(Contract.file(name), StandardCharsets.UTF_8)
                .replace("\"$id\": \"", "\"$id\": \"https://contracts.test/");
        assertThat(SchemaRegistry.withDefaultDialect(SpecificationVersion.DRAFT_2020_12)
                        .getSchema(schema)
                        .validate(event.toString(), InputFormat.JSON))
                .isEmpty();
    }
}
