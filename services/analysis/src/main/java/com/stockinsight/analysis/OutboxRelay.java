package com.stockinsight.analysis;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Date;
import java.util.List;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.amqp.AmqpException;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.core.MessageBuilder;
import org.springframework.amqp.core.MessageBuilderSupport;
import org.springframework.amqp.core.MessageDeliveryMode;
import org.springframework.amqp.core.TopicExchange;
import org.springframework.amqp.rabbit.core.RabbitTemplate;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.MediaType;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionTemplate;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** outbox의 이벤트를 RabbitMQ로 보낸다. RabbitMQ가 멈춰도 이벤트는 outbox에 남아 다음에 간다. */
@Component
class OutboxRelay {
    static final String EXCHANGE = "analysis.events";
    private static final int BATCH = 100;
    private static final long CONFIRM_TIMEOUT_MILLIS = 10_000;
    private static final Logger log = LoggerFactory.getLogger(OutboxRelay.class);

    /** 연결할 때마다 만들어 둔다. 받는 큐는 받는 서비스가 만든다. */
    @Configuration
    static class Exchange {
        @Bean
        TopicExchange events() {
            return new TopicExchange(EXCHANGE, true, false);
        }
    }

    private record Envelope(UUID eventId, String type, int version, Instant occurredAt, JsonNode data) {}

    private final Outbox outbox;
    private final RabbitTemplate rabbit;
    private final TransactionTemplate transaction;
    private final JsonMapper json;
    private boolean failing;

    OutboxRelay(Outbox outbox, RabbitTemplate rabbit, TransactionTemplate transaction, JsonMapper json) {
        this.outbox = outbox;
        this.rabbit = rabbit;
        this.transaction = transaction;
        this.json = json;
    }

    @Scheduled(fixedDelayString = "PT1S")
    void relay() {
        try {
            while (sendBatch() == BATCH) {
                // 밀린 것을 이어서 보낸다
            }
            failing = false;
        } catch (AmqpException exception) {
            // 1초마다 다시 하므로 처음 한 번만 기록한다.
            if (!failing) {
                log.warn("이벤트를 보내지 못해 outbox에 남겨 둔다", exception);
            }
            failing = true;
        }
    }

    /** 보낸 뒤 적기 전에 멈추면 같은 번호로 다시 보낸다. 받는 쪽이 번호로 거른다. */
    private int sendBatch() {
        return transaction.execute(status -> {
            List<Outbox.Event> events = outbox.takeWaiting(BATCH);
            if (!events.isEmpty()) {
                rabbit.<Void>invoke(channel -> {
                    events.forEach(event -> channel.send(EXCHANGE, event.type(), message(event)));
                    channel.waitForConfirmsOrDie(CONFIRM_TIMEOUT_MILLIS);
                    return null;
                });
                outbox.markSent(events);
            }
            return events.size();
        });
    }

    private Message message(Outbox.Event event) {
        Envelope envelope = new Envelope(event.eventId(), event.type(), 1, event.occurredAt(), event.data());
        MessageBuilderSupport<Message> message = MessageBuilder.withBody(json.writeValueAsBytes(envelope))
                .setContentType(MediaType.APPLICATION_JSON_VALUE)
                .setContentEncoding(StandardCharsets.UTF_8.name())
                .setDeliveryMode(MessageDeliveryMode.PERSISTENT)
                .setMessageId(event.eventId().toString())
                .setType(event.type())
                .setTimestamp(Date.from(event.occurredAt()));
        if (event.traceparent() != null) {
            message.setHeader("traceparent", event.traceparent());
        }
        return message.build();
    }
}
