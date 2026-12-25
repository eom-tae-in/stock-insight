import {
  type Attributes,
  type Context,
  type SpanKind,
  context,
  propagation,
  trace,
} from '@opentelemetry/api'
import { AsyncLocalStorageContextManager } from '@opentelemetry/context-async-hooks'
import { W3CTraceContextPropagator } from '@opentelemetry/core'
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http'
import { resourceFromAttributes } from '@opentelemetry/resources'
import {
  BatchSpanProcessor,
  ParentBasedSampler,
  type Sampler,
  SamplingDecision,
  type SpanProcessor,
  TraceIdRatioBasedSampler,
  TracerProvider,
} from '@opentelemetry/sdk-trace'

/**
 * 추적을 켠다(ADR-0040). Next.js가 요청마다 만드는 기록이 모두 여기로 온다.
 * 보낼 곳(OTEL_EXPORTER_OTLP_TRACES_ENDPOINT)이 없으면 번호만 만든다.
 */
export function startTracing(
  ratio = Number(process.env.OTEL_TRACES_SAMPLER_ARG ?? 0),
  processors: SpanProcessor[] = process.env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT
    ? [new BatchSpanProcessor({ exporter: new OTLPTraceExporter() })]
    : []
): TracerProvider {
  if (!(ratio >= 0 && ratio <= 1))
    throw new Error('OTEL_TRACES_SAMPLER_ARG는 0과 1 사이의 수다')
  const provider = new TracerProvider({
    resource: resourceFromAttributes({ 'service.name': 'web' }),
    sampler: new ParentBasedSampler({ root: apiOnly(ratio) }),
    spanProcessors: processors,
  })
  context.setGlobalContextManager(new AsyncLocalStorageContextManager())
  propagation.setGlobalPropagator(new W3CTraceContextPropagator())
  trace.setGlobalTracerProvider(provider)
  return provider
}

/** 화면은 데이터를 API로만 받으므로 API 요청만, 그 가운데 ratio만큼 남긴다. 뒤의 서비스는 이 결정을 따른다. */
function apiOnly(ratio: number): Sampler {
  const some = new TraceIdRatioBasedSampler(ratio)
  return {
    shouldSample(
      parent: Context,
      traceId: string,
      _name: string,
      _kind: SpanKind,
      attributes: Attributes
    ) {
      return String(attributes['http.target']).startsWith('/api/')
        ? some.shouldSample(parent, traceId)
        : { decision: SamplingDecision.NOT_RECORD }
    },
    toString: () => `ApiOnly{${some.toString()}}`,
  }
}
