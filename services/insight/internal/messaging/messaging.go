// Package messaging은 RabbitMQ에서 시계열이 바뀐 것을 받는다(ADR-0005).
package messaging

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	// MarketExchange와 TrendExchange는 이벤트가 오는 곳이다. routing key는 이벤트의 type이다.
	MarketExchange = "market-data.events"
	TrendExchange  = "trend-data.events"
	// Queue는 이 서비스가 받는 큐, DeadQueue는 처리하지 못한 것을 30일 두는 큐다.
	Queue     = "insight"
	DeadQueue = "insight.dead"
)

const (
	pricesUpdated   = "prices.updated"
	splitDetected   = "split.detected"
	interestUpdated = "interest.updated"

	keepDead    = 30 * 24 * time.Hour
	maxAttempts = 5
)

// Messenger는 이벤트를 받아 저장한다. 여러 대가 함께 돌아도 된다.
type Messenger struct {
	URL   string
	Store *store.Store
	Now   func() time.Time
	// Changed는 다시 계산할 것이 생겼을 때 부른다.
	Changed func()
	// RetryWait는 다시 연결하거나 처리하기 전에 쉬는 시간이다.
	RetryWait time.Duration
}

// Run은 ctx가 끝날 때까지 연결을 유지한다. RabbitMQ가 멈춰도 이벤트는 보낸 쪽에 남는다.
func (m *Messenger) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := m.session(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("messaging reconnects", "error", err)
		}
		sleep(ctx, m.RetryWait)
	}
}

func (m *Messenger) session(ctx context.Context) error {
	conn, err := amqp.DialConfig(m.URL, amqp.Config{
		Heartbeat:  10 * time.Second,
		Properties: amqp.Table{"connection_name": "insight"},
	})
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck // 끊는 중이다
	channel, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := declare(channel); err != nil {
		return err
	}
	if err := channel.Qos(20, 0, false); err != nil {
		return err
	}
	deliveries, err := channel.Consume(Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	slog.Info("messaging started")
	return m.receive(ctx, deliveries)
}

// declare는 이 서비스가 쓰는 것을 만든다. 이미 있으면 그대로다. 보내는 쪽이 먼저 뜨지 않아도 되게 그쪽 exchange도 만든다.
func declare(channel *amqp.Channel) error {
	for _, name := range []string{MarketExchange, TrendExchange} {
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
	for name, exchange := range map[string]string{
		pricesUpdated: MarketExchange, splitDetected: MarketExchange, interestUpdated: TrendExchange,
	} {
		if err := channel.QueueBind(Queue, name, exchange, false, nil); err != nil {
			return err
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
	for attempt := 1; ; {
		err := m.handle(ctx, delivery.Body)
		switch {
		case err == nil:
			return delivery.Ack(false)
		case ctx.Err() != nil:
			return nil // ack하지 않은 것은 다시 온다
		case errors.Is(err, errInvalid) || attempt >= maxAttempts:
			slog.Error("event goes to dead queue", "event", delivery.MessageId, "type", delivery.RoutingKey, "error", err)
			return delivery.Reject(false)
		}
		slog.Warn("event failed", "event", delivery.MessageId, "type", delivery.RoutingKey, "attempt", attempt, "error", err)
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
