package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	appmetrics "github.com/yagavi/llm-inference-logger/pkg/metrics"
)

func newRouter(s *server) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{
			"http://localhost:3000", "http://127.0.0.1:3000",
			"http://localhost:3001", "http://127.0.0.1:3001",
			"http://localhost:3002", "http://127.0.0.1:3002",
		},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
	}))
	r.Use(func(next http.Handler) http.Handler {
		return appmetrics.Middleware("backend", next)
	})

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	r.Handle("/metrics", promhttp.Handler())

	r.Post("/api/session", s.createSession)
	r.Post("/api/conversations", s.createConversation)
	r.Get("/api/conversations", s.listConversations)
	r.Get("/api/conversations/{id}/messages", s.getMessages)
	r.Post("/api/conversations/{id}/chat", s.chat)
	r.Post("/api/conversations/{id}/chat/stream", s.chatStream)
	r.Get("/api/inference-logs", s.listInferenceLogs)
	r.Post("/api/conversations/{id}/cancel", s.cancelConversation)
	r.Post("/api/conversations/{id}/resume", s.resumeConversation)
	return r
}
