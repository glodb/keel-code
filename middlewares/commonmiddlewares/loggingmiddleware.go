/**
* @author: @aafaq
* @description:Don't get confused by name, this middleware do too much than just logging
* 1- It logs the request and response
* 2- It also creates the response map and return it to the client
* 3- It records the metrics
* 4- It records the errors
* 5- It records the business metrics
* 6- It records the system metrics
* 7- It records the security metrics
* 8- It records the performance metrics
* 9- It records the security metrics
* @created: 2024-08-01
* @updated: 2025-08-01
 */

package commonmiddlewares

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"time"

	"keel-code/settings/metrics"

	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/logger"
	"github.com/glodb/keel/settings/tracing"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
)

type LoggingMiddleware struct {
}

// LoggingMiddleware provides structured logging for HTTP requests

func (u *LoggingMiddleware) GetHandlerFunc() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		// Duplicate the request body so we can read it later
		var bodyBytes []byte
		if c.Request.Body != nil {
			bodyBytes, _ = io.ReadAll(c.Request.Body)
			// Reset the request body so the next handler can read it
			c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

		}

		// Observability added here
		// Get service configuration
		config := configmanager.GetInstance()
		serviceName := config.ServiceLBName

		// Start tracing span
		tracer := tracing.GetInstance()
		ctx, span := tracer.TraceHTTPRequest(c.Request.Context(), c.Request.Method, c.Request.URL.Path, "")
		defer span.End()

		// Set trace context in gin context
		c.Request = c.Request.WithContext(ctx)

		// Add trace IDs to response headers
		traceID := tracer.GetTraceID(ctx)
		spanID := tracer.GetSpanID(ctx)
		c.Header("X-Trace-ID", traceID)
		c.Header("X-Span-ID", spanID)

		// Add trace context to gin context
		c.Set("traceID", traceID)
		c.Set("spanID", spanID)

		// Record in-flight request
		metricsInstance := metrics.GetInstance()
		metricsInstance.IncrementHTTPRequestInFlight(serviceName)
		defer metricsInstance.DecrementHTTPRequestInFlight(serviceName)

		// Add request ID to context if not present
		if c.GetString("requestID") == "" {
			requestID := generateRequestID()
			c.Set("requestID", requestID)
		}

		// Log request start
		logger.Log().Debug("HTTP request started",
			logger.StringField("method", c.Request.Method),
			logger.StringField("path", c.Request.URL.Path),
			logger.StringField("remote_addr", c.ClientIP()),
			logger.StringField("user_agent", c.Request.UserAgent()),
			logger.StringField("request_id", c.GetString("requestID")),
			logger.StringField("trace_id", traceID),
			logger.StringField("span_id", spanID),
		)

		// Process request
		c.Next()

		// Calculate duration
		duration := time.Since(start)
		requestID := generateRequestID()
		// Get user ID from context if available

		returnMap := map[string]interface{}{}

		var err any
		var data any

		if apiError, exists := c.Get("error"); exists {
			if apiError == nil {
				err = ""
			} else {
				switch val := apiError.(type) {
				case error:
					err = val.Error()
				case map[string][]string:
					returnMap["validation_errors"] = val
					jsonBytes, _ := sonic.Marshal(val)
					err = string(jsonBytes)
					metricsInstance.RecordValidationErrors(c.Request.URL.Path, c.Request.Method, string(jsonBytes), serviceName)
				default:
					err = val
				}
				returnMap["error"] = err
			}
		} else {
			err = ""
		}

		if contextData, exists := c.Get("data"); exists {
			returnMap["data"] = contextData
			dataBytes, _ := sonic.Marshal(contextData)

			maxPrintableSize := 5 * 1024
			if len(dataBytes) > maxPrintableSize {
				dataBytes = dataBytes[:maxPrintableSize]
			}
			data = string(dataBytes)
		} else {
			data = ""
		}

		httpcode := c.GetUint("httpcode")
		metricsInstance.RecordAPICall(c.Request.URL.Path, c.Request.Method, strconv.Itoa(int(httpcode)), serviceName, duration)

		if httpcode == 0 {
			httpcode = 204
		}

		code := c.GetInt("code")

		if code == 0 {
			code = 204
		}

		message := c.GetString("message")

		// Get response status
		status := strconv.Itoa(c.Writer.Status())

		// Update span with final status
		span.SetAttributes(attribute.String("http.status_code", status))

		// Record comprehensive metrics
		metricsInstance.RecordHTTPRequest(c.Request.Method, c.Request.URL.Path, status, serviceName, duration)

		// Record business metrics based on path
		recordBusinessMetrics(c, serviceName, status)

		// Record system metrics periodically (every 10th request)
		if time.Now().UnixNano()%10 == 0 {
			recordSystemMetrics(serviceName)
		}

		// Log request completion
		logger.Log().Debug("HTTP request completed",
			logger.StringField("method", c.Request.Method),
			logger.StringField("path", c.Request.URL.Path),
			logger.StringField("status", status),
			logger.DurationField("duration", duration),
			logger.StringField("request_id", c.GetString("requestID")),
			logger.StringField("trace_id", traceID),
			logger.StringField("span_id", spanID),
		)

		// Log slow requests (performance monitoring)
		if duration > 1*time.Second {
			logger.Log().Warn("Slow HTTP request detected",
				logger.StringField("method", c.Request.Method),
				logger.StringField("path", c.Request.URL.Path),
				logger.DurationField("duration", duration),
				logger.StringField("request_id", c.GetString("requestID")),
				logger.StringField("trace_id", traceID),
			)
		}

		// Handle errors (error tracking)
		if len(c.Errors) > 0 {
			for _, err := range c.Errors {
				// Record error in tracing
				tracer.RecordError(ctx, err.Err)

				// Record error in metrics
				metricsInstance.RecordError("http_request", "middleware", serviceName)
				metricsInstance.RecordError("http_error", "middleware", serviceName)

				// Log error with full context
				logger.Log().Error("HTTP request error",
					logger.ErrorField("err", err.Err),
					logger.StringField("method", c.Request.Method),
					logger.StringField("path", c.Request.URL.Path),
					logger.StringField("status", status),
					logger.StringField("request_id", c.GetString("requestID")),
					logger.StringField("trace_id", traceID),
					logger.StringField("span_id", spanID),
				)
			}
		}

		if err != nil {
			tracer.RecordError(ctx, errors.New(err.(string)))
			// Record error in metrics
			metricsInstance.RecordError("api_error", "component", serviceName)
		} else {
			err = ""
		}

		returnMap["code"] = code
		returnMap["message"] = message
		returnMap["httpcode"] = httpcode
		returnMap["request_id"] = requestID
		returnMap["response_time"] = duration.Seconds()
		returnMap["api_version_received"] = c.GetString("version")
		returnMap["current_version"] = configmanager.GetInstance().ServiceVersion.String()
		returnMap["min_version"] = configmanager.GetInstance().GetString("serviceMinVersion")
		returnMap["service_name"] = configmanager.GetInstance().ServiceLBName
		returnMap["caller"] = fmt.Sprintf("%s:%d", c.GetString("callerFile"), c.GetInt("callerLine"))

		// Log the request with structured fields
		logger.Log().Info("HTTP Request",
			logger.StringField("service_name", configmanager.GetInstance().ServiceLBName),
			logger.StringField("caller", fmt.Sprintf("%s:%d", c.GetString("callerFile"), c.GetInt("callerLine"))),
			logger.StringField("request_id", requestID),
			logger.StringField("returned_data", data.(string)),
			logger.StringField("returned_errors", err.(string)),
			logger.IntField("httpcode", int(httpcode)),
			logger.IntField("code", code),
			logger.StringField("api_version_received", c.GetString("apiVersionReceived")),
			logger.StringField("current_version", configmanager.GetInstance().ServiceVersion.String()),
			logger.StringField("min_version", configmanager.GetInstance().GetString("serviceMinVersion")),
			logger.StringField("service_name", configmanager.GetInstance().ServiceLBName),
			logger.StringField("message", message),
			logger.StringField("method", c.Request.Method),
			logger.StringField("path", path),
			logger.StringField("raw_query", raw),
			logger.StringField("body", string(bodyBytes)),
			logger.StringField("remote_addr", c.ClientIP()),
			logger.StringField("user_agent", c.Request.UserAgent()),
			logger.IntField("status_code", c.Writer.Status()),
			logger.DurationField("duration", time.Duration(duration.Seconds())),
			logger.IntField("body_size", c.Writer.Size()),
			logger.StringField("session_id", c.GetString("session-id")),
			logger.StringField("email", c.GetString("email")),
			logger.StringField("phone", c.GetString("phone")),
			logger.StringField("user_id", c.GetString("userId")),
			logger.IntField("role", c.GetInt("role")),
			logger.StringField("version", c.GetString("version")),
			logger.StringField("platform", c.GetString("platform")),
		)
		c.JSON(int(httpcode), returnMap)
	}
}

// SecurityLoggingMiddleware logs security-related events
func SecurityLoggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Log authentication attempts
		if c.Request.Method == "POST" && (c.Request.URL.Path == "/api/login" || c.Request.URL.Path == "/api/verifyOtp") {
			c.Next()

			success := c.Writer.Status() == 200
			logger.Log().LogSecurity(
				"authentication_attempt",
				"", // userID will be empty for failed attempts
				c.ClientIP(),
				success,
			)
			return
		}

		// Log unauthorized access attempts
		if c.Writer.Status() == 401 || c.Writer.Status() == 403 {
			logger.Log().LogSecurity(
				"unauthorized_access",
				"",
				c.ClientIP(),
				false,
			)
		}

		c.Next()
	}
}

// recordBusinessMetrics records business-specific metrics
func recordBusinessMetrics(c *gin.Context, serviceName, status string) {
	metricsInstance := metrics.GetInstance()
	path := c.Request.URL.Path
	method := c.Request.Method

	// User registration metrics
	if path == "/api/register" && method == "POST" {
		if status == "200" {
			metricsInstance.RecordUserRegistration("success", serviceName)
		} else {
			metricsInstance.RecordUserRegistration("failed", serviceName)
		}
	}

	// User login metrics
	if path == "/api/login" && method == "POST" {
		if status == "200" {
			metricsInstance.RecordUserLogin("success", serviceName)
		} else {
			metricsInstance.RecordUserLogin("failed", serviceName)
			metricsInstance.RecordUserLoginFailed("invalid_credentials", serviceName)
		}
	}
}

// recordSystemMetrics records system-level metrics
func recordSystemMetrics(serviceName string) {
	metricsInstance := metrics.GetInstance()

	// Record goroutine count
	metricsInstance.RecordGoroutines(serviceName, float64(runtime.NumGoroutine()))

	// Record memory usage
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	metricsInstance.RecordMemoryUsage("alloc", serviceName, float64(m.Alloc))
	metricsInstance.RecordMemoryUsage("total_alloc", serviceName, float64(m.TotalAlloc))
	metricsInstance.RecordMemoryUsage("sys", serviceName, float64(m.Sys))
	metricsInstance.RecordMemoryUsage("num_gc", serviceName, float64(m.NumGC))
}

// generateRequestID generates a fast, random request ID
func generateRequestID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(int64(time.Now().UnixNano()%1000), 36)
}
