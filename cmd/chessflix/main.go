package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/TobiahRex/chess-flix-server/internal/adapter"
	"github.com/TobiahRex/chess-flix-server/internal/httpapi"
	"github.com/TobiahRex/chess-flix-server/internal/study"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	count, err := strconv.Atoi(env("CHESS_WORKERS", "1"))
	if err != nil || count < 1 {
		log.Fatal("CHESS_WORKERS must be a positive integer")
	}
	workers := make([]study.Engine, count)
	for i := range workers {
		workers[i] = adapter.NewEngine(env("CHESS_PYTHON", "python3"), "chessflix/worker.py")
	}
	engine := adapter.NewPool(workers...)
	service := study.New(engine, 16<<20)
	reader := adapter.NewPositionReader(service, &http.Client{Timeout: 30 * time.Second}, os.Getenv("CHESS_VISION_API_KEY"), env("CHESS_VISION_MODEL", "gpt-4.1-mini"))
	readings := study.New(reader, 2<<20)
	archive := adapter.Archive{Client: &http.Client{Timeout: 15 * time.Second}}
	origins := strings.Split(env("CHESS_FLIX_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000"), ",")
	server := http.Server{Addr: env("HOST", "") + ":" + env("PORT", "5001"), Handler: httpapi.Handler(service, readings, archive, origins), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server.BaseContext = func(_ net.Listener) context.Context { return ctx }
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	// Opening the site requests this position. Start it while the HTTP server comes up.
	go func() {
		warm, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := study.Command{Kind: "position", Body: json.RawMessage(`{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"}`)}
		service.Follow(warm, cmd, func(study.Event) error { return nil })
	}()
	log.Printf("Chess Flix listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	engine.Reset(context.Background())
}
