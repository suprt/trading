package interceptors

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Logger(logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		duration := time.Since(start)

		fields := []zap.Field{
			zap.String("method", info.FullMethod),
			zap.Duration("duration", duration),
		}
		if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
			fields = append(fields,
				zap.String("trace_id", sc.TraceID().String()),
				zap.String("span_id", sc.SpanID().String()),
			)
		}
		if id, ok := RequestIDFromContext(ctx); ok {
			fields = append(fields, zap.String("request_id", id))
		}

		if err != nil {
			stat, _ := status.FromError(err)
			fields = append(fields,
				zap.String("status_code", stat.Code().String()),
				zap.String("status_message", stat.Message()),
			)
			switch stat.Code() {
			case codes.InvalidArgument,
					codes.NotFound,
					codes.AlreadyExists,
					codes.PermissionDenied,
					codes.Unauthenticated,
					codes.FailedPrecondition,
					codes.OutOfRange,
					codes.Canceled:
				fields = append(fields, zap.String("error_kind", "client"))
				logger.Debug("request failed", fields...)
			case codes.ResourceExhausted:
				fields = append(fields, zap.String("error_kind", "rate_limit"))
				logger.Debug("request rate limited", fields...)
			default:
				fields = append(fields, zap.String("error_kind", "server"))
				logger.Error("request failed", fields...)
			}
			return resp, err
		}
		logger.Debug("request done", fields...)
		return resp, nil

	}
}
