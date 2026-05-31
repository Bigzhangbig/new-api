package responses_metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Labels for Responses API metrics
const (
	LabelModel     = "model"
	LabelStatus    = "status"     // success, error
	LabelErrorCode = "error_code" // error type code
	LabelPath      = "path"       // /v1/responses or /v1/responses/compact
	LabelMethod    = "method"     // native, via_chat
	LabelStreaming = "streaming"  // true, false
)

var (
	// RequestTotal counts total Responses API requests
	RequestTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "requests_total",
			Help:      "Total number of Responses API requests",
		},
		[]string{LabelModel, LabelStatus, LabelPath, LabelMethod, LabelStreaming},
	)

	// RequestDuration tracks request duration in seconds
	RequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "request_duration_seconds",
			Help:      "Duration of Responses API requests in seconds",
			Buckets:   []float64{0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300},
		},
		[]string{LabelModel, LabelStatus, LabelPath, LabelMethod, LabelStreaming},
	)

	// ConversionSuccessTotal counts Responses-to-Chat conversion successes
	ConversionSuccessTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "conversion_success_total",
			Help:      "Total number of successful Responses-to-Chat format conversions",
		},
		[]string{LabelModel, LabelPath},
	)

	// ConversionErrorTotal counts Responses-to-Chat conversion errors
	ConversionErrorTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "conversion_error_total",
			Help:      "Total number of failed Responses-to-Chat format conversions",
		},
		[]string{LabelModel, LabelPath, LabelErrorCode},
	)

	// ConversionDuration tracks conversion latency in seconds
	ConversionDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "conversion_duration_seconds",
			Help:      "Duration of Responses-to-Chat format conversion in seconds",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		},
		[]string{LabelModel, LabelPath, LabelMethod},
	)

	// ToolExecutionTotal counts tool execution attempts
	ToolExecutionTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "tool_executions_total",
			Help:      "Total number of tool executions in Responses API requests",
		},
		[]string{LabelModel, "tool_name", LabelStatus},
	)

	// ToolExecutionDuration tracks tool execution duration
	ToolExecutionDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "tool_execution_duration_seconds",
			Help:      "Duration of tool executions in seconds",
			Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
		[]string{LabelModel, "tool_name"},
	)

	// SessionLoadTotal counts session load attempts
	SessionLoadTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "session_load_total",
			Help:      "Total number of session load attempts",
		},
		[]string{LabelModel, LabelStatus},
	)

	// SessionSaveTotal counts session save attempts
	SessionSaveTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "session_save_total",
			Help:      "Total number of session save attempts",
		},
		[]string{LabelModel, LabelStatus},
	)

	// IterationCount tracks tool loop iterations
	IterationCount = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "newapi",
			Subsystem: "responses",
			Name:      "iteration_count",
			Help:      "Number of tool loop iterations per request",
			Buckets:   []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		},
		[]string{LabelModel},
	)
)

// RequestTimer is a helper for timing Requests
type RequestTimer struct {
	start    time.Time
	model    string
	status   string
	path     string
	method   string
	streaming string
}

// NewRequestTimer starts timing a request
func NewRequestTimer(model, status, path, method, streaming string) *RequestTimer {
	return &RequestTimer{
		start:    time.Now(),
		model:    model,
		status:   status,
		path:     path,
		method:   method,
		streaming: streaming,
	}
}

// Stop records the request duration
func (t *RequestTimer) Stop(status string) {
	duration := time.Since(t.start).Seconds()
	RequestDuration.WithLabelValues(t.model, status, t.path, t.method, t.streaming).Observe(duration)
	RequestTotal.WithLabelValues(t.model, status, t.path, t.method, t.streaming).Inc()
}

// ConversionTimer is a helper for timing conversions
type ConversionTimer struct {
	start  time.Time
	model  string
	path   string
	method string
}

// NewConversionTimer starts timing a conversion
func NewConversionTimer(model, path, method string) *ConversionTimer {
	return &ConversionTimer{
		start:  time.Now(),
		model:  model,
		path:   path,
		method: method,
	}
}

// Stop records the conversion duration
func (t *ConversionTimer) Stop(success bool, errorCode string) {
	duration := time.Since(t.start).Seconds()
	ConversionDuration.WithLabelValues(t.model, t.path, t.method).Observe(duration)
	if success {
		ConversionSuccessTotal.WithLabelValues(t.model, t.path).Inc()
	} else {
		ConversionErrorTotal.WithLabelValues(t.model, t.path, errorCode).Inc()
	}
}
