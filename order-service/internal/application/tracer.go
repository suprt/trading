package application

import "go.opentelemetry.io/otel"

var appTracer = otel.Tracer("order-service/application")
