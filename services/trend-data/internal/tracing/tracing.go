// Package tracing은 한 요청을 거치는 서비스마다 같은 추적 번호로 잇는다(ADR-0040).
package tracing

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Start는 추적을 켜고, 남은 것을 보내고 끄는 함수를 준다. 무엇을 남길지는 요청을 처음 받은 web이 정하고
// 여기서는 따르기만 한다. OTEL_EXPORTER_OTLP_TRACES_ENDPOINT가 없으면 번호만 잇고 보내지 않는다.
func Start(ctx context.Context, service string) (stop func(), err error) {
	options := []sdktrace.TracerProviderOption{
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.NeverSample())),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, err
		}
		options = append(options, sdktrace.WithBatcher(exporter))
	}
	provider := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { slog.Warn("traces were not sent", "error", err) }))
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			slog.Warn("last traces were not sent", "error", err)
		}
	}, nil
}

// Handler는 받은 API 요청을 추적한다. 상태 확인은 뺀다.
func Handler(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "", otelhttp.WithFilter(func(r *http.Request) bool {
		return strings.HasPrefix(r.URL.Path, "/api/")
	}))
}

// Transport는 다른 서비스에 추적 번호를 넘긴다. 주소를 남기므로 인증키를 주소에 적는 공급원에는 쓰지 않는다.
func Transport() http.RoundTripper {
	return otelhttp.NewTransport(http.DefaultTransport)
}

// Receive는 이벤트를 처리하는 일을 그 이벤트를 만든 요청에 잇는다.
func Receive(ctx context.Context, delivery amqp.Delivery) (context.Context, trace.Span) {
	parent, _ := delivery.Headers["traceparent"].(string)
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{"traceparent": parent})
	return otel.Tracer("messaging").Start(ctx, "process "+delivery.RoutingKey, trace.WithSpanKind(trace.SpanKindConsumer))
}

// NewPool은 조회마다 걸린 시간을 남기는 DB 연결을 만든다. 조회에 넣은 값은 남기지 않는다.
func NewPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithDisableConnectionDetailsInAttributes())
	return pgxpool.NewWithConfig(ctx, config)
}

// LogHandler는 요청을 처리하며 남긴 로그에 추적 번호를 붙인다.
type LogHandler struct{ slog.Handler }

// Handle은 ctx에 추적 번호가 있으면 더해 적는다.
func (h LogHandler) Handle(ctx context.Context, record slog.Record) error {
	if span := trace.SpanContextFromContext(ctx); span.HasTraceID() {
		record.AddAttrs(slog.String("trace_id", span.TraceID().String()))
	}
	return h.Handler.Handle(ctx, record)
}

// WithAttrs는 추적 번호를 계속 붙이게 한다.
func (h LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return LogHandler{h.Handler.WithAttrs(attrs)}
}

// WithGroup은 추적 번호를 계속 붙이게 한다.
func (h LogHandler) WithGroup(name string) slog.Handler { return LogHandler{h.Handler.WithGroup(name)} }
