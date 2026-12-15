// Package middleware provides HTTP middleware.
package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

func Logger(log *slog.Logger) gin.HandlerFunc {
	// slowRequestThreshold marks a request worth surfacing separately so slow
	// paths can be grepped without scanning every http_request line.
	const slowRequestThreshold = 500 * time.Millisecond
	return func(c *gin.Context) {
		start := time.Now()

		// Get trace ID from context (set by Tracing middleware). This is the.
		// single correlation ID and matches the trace_id in error/panic logs.
		traceID := GetTraceID(c)

		c.Next()

		dur := time.Since(start)
		log.Info("http_request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", dur.Milliseconds(),
			"remote", c.ClientIP(),
			"trace_id", traceID,
		)
		if dur >= slowRequestThreshold {
			log.Warn("slow_request",
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"status", c.Writer.Status(),
				"duration_ms", dur.Milliseconds(),
				"remote", c.ClientIP(),
				"trace_id", traceID,
			)
		}
	}
}
