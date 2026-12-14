package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/api"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func main() {
	port := flag.Int("port", 8080, "loopback HTTP port (0 selects a free port)")
	artifactDir := flag.String("artifacts", "build/artifacts", "local content-addressed storage")
	dashboard := flag.String("dashboard", "", "local dashboard asset directory")
	reports := flag.String("reports", "build", "generated dashboard reports")
	flag.Parse()
	artifacts, err := storage.Open(*artifactDir)
	if err != nil {
		log.Fatal(err)
	}
	lock, err := artifacts.LockRuntime(false)
	if err != nil {
		log.Fatal(err)
	}
	defer lock.Close()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	handler := api.NewLoggedRuntimeHandler(scheduler.NewPostgres(), artifacts, logger)

	if *dashboard != "" {
		handler = api.Dashboard(handler, *dashboard, *reports)
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil {
				host = r.Host
			}
			if (host != "127.0.0.1" && !strings.EqualFold(host, "localhost")) ||
				(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
				http.Error(w, "local clients only", http.StatusForbidden)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
			handler.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	fmt.Println(listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
