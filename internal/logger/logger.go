package logger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
)

type contextKey string

const traceIDKey contextKey = "trace_id"

// Setup 初始化全局 JSON 结构化日志
func Setup() {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	slog.SetDefault(slog.New(handler))
}

// WithTraceID 生成或注入 TraceID 到 Context
func WithTraceID(ctx context.Context) context.Context {
	b := make([]byte, 8)
	rand.Read(b)
	traceID := hex.EncodeToString(b)
	return context.WithValue(ctx, traceIDKey, traceID)
}

// Ctx 从 Context 提取 TraceID 并返回一个绑定了该 ID 的 Logger 实例
func Ctx(ctx context.Context) *slog.Logger {
	if traceID, ok := ctx.Value(traceIDKey).(string); ok {
		return slog.With("trace_id", traceID)
	}
	return slog.Default()
}
