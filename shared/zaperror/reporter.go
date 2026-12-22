package zaperror

import (
	"context"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

type Reporter struct {
	logger *zap.Logger
}

func NewReporter(logger *zap.Logger) *Reporter {
	return &Reporter{logger: logger}
}

func (r *Reporter) Report(ctx context.Context, err error, attrs map[string]string) {
	fields := make([]zap.Field, 0, len(attrs)+3)
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		fields = append(fields, zap.String("trace_id", sc.TraceID().String()),
			zap.String("span_id", sc.SpanID().String()),
		)
	}
	for k, v := range attrs {
		fields = append(fields, zap.String(k, v))
	}
	fields = append(fields, zap.Error(err))
	r.logger.Warn("reported error", fields...)
}
