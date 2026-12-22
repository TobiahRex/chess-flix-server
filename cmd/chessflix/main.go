package main

import (
	"context"
	"errors"
	"github.com/TobiahRex/chess-flix-server/internal/adapter"
	"github.com/TobiahRex/chess-flix-server/internal/httpapi"
	"github.com/TobiahRex/chess-flix-server/internal/study"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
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
	engine := adapter.NewEngine(env("CHESS_PYTHON", "python3"), "chessflix/worker.py")
	service := study.New(engine, 16<<20)
	archive := adapter.Archive{Client: &http.Client{Timeout: 15 * time.Second}}
	origins := strings.Split(env("CHESS_FLIX_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000"), ",")
	server := http.Server{Addr: env("HOST", "") + ":" + env("PORT", "5001"), Handler: httpapi.Handler(service, archive, origins), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server.BaseContext = func(_ net.Listener) context.Context { return ctx }
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Printf("Chess Flix listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	engine.Reset(context.Background())
}
