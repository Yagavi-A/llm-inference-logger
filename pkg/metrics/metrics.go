package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total HTTP requests",
	}, []string{"service", "method", "path", "status"})

	HTTPRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"service", "method", "path"})

	LLMRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "llm_requests_total",
		Help: "Total LLM requests",
	}, []string{"service", "status"})

	LLMRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "llm_request_duration_seconds",
		Help:    "LLM request duration in seconds",
		Buckets: []float64{0.25, 0.5, 1, 2, 5, 10, 20, 40, 60},
	}, []string{"service"})

	KafkaMessagesConsumed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "kafka_messages_consumed_total",
		Help: "Total Kafka messages consumed",
	})

	KafkaConsumeErrors = promauto.NewCounter(prometheus.CounterOpts{
		Name: "kafka_consume_errors_total",
		Help: "Total Kafka consume errors",
	})

	IngestionRecordsStored = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ingestion_records_stored_total",
		Help: "Total inference logs stored",
	})

	KafkaPublishErrors = promauto.NewCounter(prometheus.CounterOpts{
		Name: "kafka_publish_errors_total",
		Help: "Total Kafka publish failures from LLM wrapper",
	})

	KafkaDLQPublished = promauto.NewCounter(prometheus.CounterOpts{
		Name: "kafka_dlq_published_total",
		Help: "Total messages sent to Kafka DLQ topic",
	})

	IngestionDuplicatesSkipped = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ingestion_duplicates_skipped_total",
		Help: "Duplicate inference logs skipped by idempotency key",
	})
)

func Middleware(service string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		path := r.URL.Path
		HTTPRequestsTotal.WithLabelValues(service, r.Method, path, strconv.Itoa(rw.status)).Inc()
		HTTPRequestDuration.WithLabelValues(service, r.Method, path).Observe(time.Since(start).Seconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}
