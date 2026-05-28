package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	appmetrics "github.com/yagavi/llm-inference-logger/pkg/metrics"
	"github.com/yagavi/llm-inference-logger/pkg/ingestion"
	"github.com/yagavi/llm-inference-logger/pkg/models"
	"github.com/yagavi/llm-inference-logger/pkg/retry"
	"github.com/yagavi/llm-inference-logger/pkg/store"
)

func main() {
	ctx := context.Background()
	databaseURL := env("DATABASE_URL", "postgres://llm:llm@localhost:5432/llm_logger?sslmode=disable")
	kafkaBrokers := strings.Split(env("KAFKA_BROKERS", "localhost:9092"), ",")
	topic := env("KAFKA_TOPIC", "inference-logs")
	group := env("KAFKA_GROUP", "ingestion-service")

	var pg *store.PostgresStore
	if err := retry.Do("postgres", 20, 3*time.Second, func() error {
		var err error
		pg, err = store.NewPostgresStore(ctx, databaseURL)
		return err
	}); err != nil {
		log.Fatalf("postgres init failed: %v", err)
	}
	defer pg.Close()

	consumerCfg := sarama.NewConfig()
	consumerCfg.Consumer.Return.Errors = true
	consumerCfg.Consumer.Offsets.Initial = sarama.OffsetOldest

	var consumer sarama.ConsumerGroup
	if err := retry.Do("kafka-consumer", 20, 3*time.Second, func() error {
		var err error
		consumer, err = sarama.NewConsumerGroup(kafkaBrokers, group, consumerCfg)
		return err
	}); err != nil {
		log.Fatalf("kafka consumer init failed: %v", err)
	}
	defer consumer.Close()

	go func() {
		for err := range consumer.Errors() {
			appmetrics.KafkaConsumeErrors.Inc()
			log.Printf("kafka consumer error: %v", err)
		}
	}()

	handler := &ingestionHandler{store: pg}
	go func() {
		for {
			if err := consumer.Consume(ctx, []string{topic}, handler); err != nil {
				appmetrics.KafkaConsumeErrors.Inc()
				log.Printf("consume loop error: %v", err)
				time.Sleep(2 * time.Second)
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return appmetrics.Middleware("ingestion-service", next)
	})
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	r.Handle("/metrics", promhttp.Handler())

	port := env("PORT", "8081")
	log.Printf("ingestion-service listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

type ingestionHandler struct {
	store *store.PostgresStore
}

func (h *ingestionHandler) Setup(_ sarama.ConsumerGroupSession) error   { return nil }
func (h *ingestionHandler) Cleanup(_ sarama.ConsumerGroupSession) error { return nil }

func (h *ingestionHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for msg := range claim.Messages() {
		appmetrics.KafkaMessagesConsumed.Inc()
		var logEntry models.InferenceLog
		if err := json.Unmarshal(msg.Value, &logEntry); err != nil {
			appmetrics.KafkaConsumeErrors.Inc()
			log.Printf("invalid log payload: %v", err)
			session.MarkMessage(msg, "")
			continue
		}
		if err := ingestion.ValidateLog(logEntry); err != nil {
			appmetrics.KafkaConsumeErrors.Inc()
			log.Printf("validation failed: %v", err)
			session.MarkMessage(msg, "")
			continue
		}
		inserted, err := h.store.InsertInferenceLog(context.Background(), logEntry)
		if err != nil {
			appmetrics.KafkaConsumeErrors.Inc()
			log.Printf("store failed: %v", err)
			continue
		}
		if !inserted {
			appmetrics.IngestionDuplicatesSkipped.Inc()
			session.MarkMessage(msg, "")
			continue
		}
		appmetrics.IngestionRecordsStored.Inc()
		session.MarkMessage(msg, "")
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
