package application

import "go.opentelemetry.io/otel"

var appTracer = otel.Tracer("user-service/application")
