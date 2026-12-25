// Package messaging은 RabbitMQ로 이벤트를 보내고 받는다(ADR-0005).
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/tracing"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/codes"
)

const (
	// Exchange는 이 서비스가 보내는 곳이다. routing key는 이벤트의 type이다.
	Exchange = "market-data.events"
	// AnalysisExchange는 구독과 조회 이벤트가 오는 곳이다.
	AnalysisExchange = "analysis.events"
	// Queue는 이 서비스가 받는 큐, DeadQueue는 처리하지 못한 것을 30일 두는 큐다.
	Queue     = "market-data"
	DeadQueue = "market-data.dead"
)

const (
	subscriptionChanged = "subscription.changed"
	seriesViewed        = "series.viewed"

	keepDead       = 30 * 24 * time.Hour
	batchSize      = 100
	confirmTimeout = 30 * time.Second
	maxAttempts    = 5
)

// Messenger는 outbox의 이벤트를 보내고 구독 이벤트를 저장한다. 여러 대가 함께 돌아도 된다.
type Messenger struct {
	URL   string
	Store *store.Store
	Now   func() time.Time
	// Subscribed는 구독이 바뀌었을 때 부른다.
	Subscribed func()
	// PollInterval은 outbox를 보는 간격, RetryWait는 다시 연결하거나 처리하기 전에 쉬는 시간이다.
	PollInterval, RetryWait time.Duration
}

// Run은 ctx가 끝날 때까지 연결을 유지한다. RabbitMQ가 멈춰도 이벤트는 outbox에 남는다.
func (m *Messenger) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := m.session(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("messaging reconnects", "error", err)
		}
		sleep(ctx, m.RetryWait)
	}
}

// session은 연결 하나로 보내고 받는다. 어느 쪽이든 끝나면 돌아온다.
func (m *Messenger) session(ctx context.Context) error {
	conn, err := amqp.DialConfig(m.URL, amqp.Config{
		Heartbeat:  10 * time.Second,
		Properties: amqp.Table{"connection_name": "market-data"},
	})
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck // 끊는 중이다
	sending, err := conn.Channel()
	if err != nil {
		return err
	}
	receiving, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := declare(receiving); err != nil {
		return err
	}
	if err := sending.Confirm(false); err != nil {
		return err
	}
	if err := receiving.Qos(20, 0, false); err != nil {
		return err
	}
	deliveries, err := receiving.Consume(Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	slog.Info("messaging started")

	ctx, cancel := context.WithCancel(ctx)
	received := make(chan error, 1)
	go func() {
		defer cancel()
		received <- m.receive(ctx, deliveries)
	}()
	sent := m.relay(ctx, sending)
	cancel()
	return errors.Join(sent, <-received)
}

// declare는 이 서비스가 쓰는 것을 만든다. 이미 있으면 그대로다. analysis가 먼저 뜨지 않아도 되게 그쪽 exchange도 만든다.
func declare(channel *amqp.Channel) error {
	for _, name := range []string{Exchange, AnalysisExchange} {
		if err := channel.ExchangeDeclare(name, amqp.ExchangeTopic, true, false, false, false, nil); err != nil {
			return err
		}
	}
	if _, err := channel.QueueDeclare(DeadQueue, true, false, false, false, amqp.Table{
		"x-queue-type": "quorum", "x-message-ttl": keepDead.Milliseconds(),
	}); err != nil {
		return err
	}
	if _, err := channel.QueueDeclare(Queue, true, false, false, false, amqp.Table{
		"x-queue-type":              "quorum",
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": DeadQueue,
		// 옮기다가 잃지 않게 DLQ가 받은 뒤에 지운다. 이때는 넘치면 거절하는 설정이 함께 있어야 한다.
		"x-dead-letter-strategy": "at-least-once",
		"x-overflow":             "reject-publish",
		// 연결이 끊긴 것도 실패로 세므로 RabbitMQ의 한도는 끈다. 횟수는 process가 센다.
		"x-delivery-limit": -1,
	}); err != nil {
		return err
	}
	for _, name := range []string{subscriptionChanged, seriesViewed} {
		if err := channel.QueueBind(Queue, name, AnalysisExchange, false, nil); err != nil {
			return err
		}
	}
	return nil
}

var errBroker = errors.New("RabbitMQ로 보내지 못했다")

// relay는 outbox를 비우고 새 이벤트를 기다린다. DB 오류로는 연결을 끊지 않는다.
// 끊으면 처리하던 이벤트가 큐로 돌아가 다시 받기를 되풀이한다.
func (m *Messenger) relay(ctx context.Context, channel *amqp.Channel) error {
	for ctx.Err() == nil {
		sent, err := m.Store.SendEvents(ctx, batchSize, m.Now(), func(events []store.Event) error {
			if err := publish(ctx, channel, events); err != nil {
				return fmt.Errorf("%w: %w", errBroker, err)
			}
			return nil
		})
		switch {
		case errors.Is(err, errBroker):
			return err
		case err != nil && ctx.Err() == nil:
			slog.Warn("outbox is not reachable", "error", err)
			sleep(ctx, m.RetryWait)
		case sent < batchSize:
			sleep(ctx, m.PollInterval)
		}
	}
	return nil
}

// publish는 RabbitMQ가 모두 받았다고 답해야 성공이다.
func publish(ctx context.Context, channel *amqp.Channel, events []store.Event) error {
	ctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	confirmations := make([]*amqp.DeferredConfirmation, 0, len(events))
	for _, event := range events {
		body, err := json.Marshal(event)
		if err != nil {
			return err
		}
		confirmation, err := channel.PublishWithDeferredConfirmWithContext(ctx, Exchange, event.Type, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    event.ID,
			Type:         event.Type,
			Timestamp:    event.OccurredAt,
			Body:         body,
		})
		if err != nil {
			return err
		}
		confirmations = append(confirmations, confirmation)
	}
	for i, confirmation := range confirmations {
		accepted, err := confirmation.WaitContext(ctx)
		if err != nil {
			return err
		}
		if !accepted {
			return fmt.Errorf("RabbitMQ가 %s 이벤트를 받지 않았다", events[i].Type)
		}
	}
	return nil
}

func (m *Messenger) receive(ctx context.Context, deliveries <-chan amqp.Delivery) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, open := <-deliveries:
			if !open {
				return errors.New("RabbitMQ 연결이 끊겼다")
			}
			if err := m.process(ctx, delivery); err != nil {
				return err
			}
		}
	}
}

var errInvalid = errors.New("약속서와 다른 이벤트")

// process는 처리한 뒤 ack한다. 모양이 틀리면 바로, 계속 실패하면 다섯 번 만에 DLQ로 보낸다.
// DB가 멈춘 동안은 메시지 탓이 아니므로 횟수를 세지 않고 기다린다.
func (m *Messenger) process(ctx context.Context, delivery amqp.Delivery) error {
	ctx, span := tracing.Receive(ctx, delivery)
	defer span.End()
	for attempt := 1; ; {
		err := m.handle(ctx, delivery.Body)
		switch {
		case err == nil:
			return delivery.Ack(false)
		case ctx.Err() != nil:
			return nil // ack하지 않은 것은 다시 온다
		case errors.Is(err, errInvalid) || attempt >= maxAttempts:
			span.SetStatus(codes.Error, "")
			slog.ErrorContext(ctx, "event goes to dead queue", "event", delivery.MessageId, "type", delivery.RoutingKey, "error", err)
			return delivery.Reject(false)
		}
		slog.WarnContext(ctx, "event failed", "event", delivery.MessageId, "type", delivery.RoutingKey, "attempt", attempt, "error", err)
		if m.Store.DB.Ping(ctx) == nil {
			attempt++
		}
		sleep(ctx, m.RetryWait)
	}
}

func sleep(ctx context.Context, wait time.Duration) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
