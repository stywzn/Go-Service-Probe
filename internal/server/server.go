package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go-service-probe/internal/agent"
	"go-service-probe/internal/config"
	"go-service-probe/internal/logger"
)

// RunRequest is the body for POST /run
type RunRequest struct {
	Prompt string `json:"prompt"`
}

// APIResponse is the standard JSON envelope for all responses
type APIResponse struct {
	Success  bool   `json:"success"`
	Data     any    `json:"data,omitempty"`
	Error    string `json:"error,omitempty"`
	TraceID  string `json:"trace_id"`
	Duration string `json:"duration_ms"`
}

// Server wraps the agent engine and exposes it over HTTP
type Server struct {
	engine  *agent.Engine
	cfg     *config.Config
	httpSrv *http.Server
}

func New(engine *agent.Engine, cfg *config.Config) *Server {
	s := &Server{engine: engine, cfg: cfg}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/tools", s.handleTools)
	mux.HandleFunc("/run", s.handleRun)

	s.httpSrv = &http.Server{
		Addr:         cfg.ServerAddr,
		Handler:      withMiddleware(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: time.Duration(cfg.ServerTimeout) * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	return s
}

// Start begins listening and blocks until ctx is cancelled
func (s *Server) Start(ctx context.Context) error {
	log := logger.Ctx(ctx)
	log.Info("HTTP server starting", "addr", s.cfg.ServerAddr)

	errCh := make(chan error, 1)
	go func() {
		if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
		log.Info("shutting down HTTP server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.httpSrv.Shutdown(shutdownCtx)
	}
}

// handleHealth is a liveness/readiness probe endpoint
// GET /health
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"status":      "ok",
		"tools_count": len(s.engine.Tools),
		"model":       s.cfg.LLMModel,
	})
}

// handleTools lists all registered agent tools
// GET /tools
func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, r, http.StatusOK, s.engine.ToolInfo())
}

// handleRun executes the agent with the given prompt
// POST /run  {"prompt": "stress test http://..."}
func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Inject trace ID for this request
	ctx := logger.WithTraceID(r.Context())
	log := logger.Ctx(ctx)
	start := time.Now()

	// Parse request body
	var req RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" {
		writeError(w, r, http.StatusBadRequest, "prompt is required")
		return
	}

	log.Info("agent request received", "prompt_len", len(req.Prompt))

	// Apply server-level timeout to the agent run
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.ServerTimeout)*time.Second)
	defer cancel()

	response, err := s.engine.Run(runCtx, req.Prompt)
	duration := fmt.Sprintf("%.0f", float64(time.Since(start).Milliseconds()))

	if err != nil {
		// Partial response: return 206 with both response and error
		if response != "" {
			log.Info("agent partial response", "duration_ms", duration, "error", err.Error())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPartialContent)
			json.NewEncoder(w).Encode(APIResponse{
				Success:  false,
				Data:     map[string]string{"response": response},
				Error:    err.Error(),
				TraceID:  logger.TraceID(ctx),
				Duration: duration,
			})
			return
		}
		log.Info("agent run failed", "duration_ms", duration, "error", err.Error())
		writeErrorWithTrace(w, r, http.StatusInternalServerError, err.Error(), logger.TraceID(ctx), duration)
		return
	}

	log.Info("agent run complete", "duration_ms", duration)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(APIResponse{
		Success:  true,
		Data:     map[string]string{"response": response},
		TraceID:  logger.TraceID(ctx),
		Duration: duration,
	})
}

// withMiddleware applies logging and recovery to all routes
func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := logger.WithTraceID(r.Context())
		log := logger.Ctx(ctx)

		// Recovery from panics
		defer func() {
			if rec := recover(); rec != nil {
				log.Error("panic recovered", "error", fmt.Sprintf("%v", rec))
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()

		start := time.Now()
		log.Info("request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r.WithContext(ctx))
		log.Info("response", "method", r.Method, "path", r.URL.Path,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Success: true,
		Data:    data,
		TraceID: logger.TraceID(r.Context()),
	})
}

func writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Success: false,
		Error:   msg,
		TraceID: logger.TraceID(r.Context()),
	})
}

func writeErrorWithTrace(w http.ResponseWriter, r *http.Request, status int, msg, traceID, duration string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Success:  false,
		Error:    msg,
		TraceID:  traceID,
		Duration: duration,
	})
}
