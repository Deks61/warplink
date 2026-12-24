package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/local/warplink/internal/server"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func main() {
	httpAddr := flag.String("http", envOr("WARPLINK_HTTP_ADDR", ":8080"), "HTTP/WSS listen address")
	udpAddr := flag.String("udp", envOr("WARPLINK_UDP_ADDR", ":51820"), "UDP relay & mini-STUN listen address")
	publicHost := flag.String("public-host", envOr("WARPLINK_PUBLIC_HOST", "127.0.0.1"), "Public domain or IP advertised to peers")
	publicUDPPort := flag.Int("public-udp-port", envIntOr("WARPLINK_PUBLIC_UDP_PORT", 51820), "Public UDP port advertised to peers")
	publicScheme := flag.String("public-scheme", envOr("WARPLINK_PUBLIC_SCHEME", "wss"), "WebSocket scheme advertised for relay fallback (ws/wss)")
	authSecret := flag.String("auth-secret", envOr("WARPLINK_AUTH_SECRET", ""), "HMAC secret for relay tokens (random if empty)")
	tlsCert := flag.String("tls-cert", envOr("WARPLINK_TLS_CERT", ""), "Optional TLS certificate file")
	tlsKey := flag.String("tls-key", envOr("WARPLINK_TLS_KEY", ""), "Optional TLS private key file")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	sig, err := server.NewSignalingServer(server.Config{
		HTTPAddr:      *httpAddr,
		UDPAddr:       *udpAddr,
		PublicHost:    *publicHost,
		PublicUDPPort: *publicUDPPort,
		PublicScheme:  *publicScheme,
		AuthSecret:    *authSecret,
		Logger:        logger,
	})
	if err != nil {
		logger.Error("failed to init signaling server", "err", err)
		os.Exit(1)
	}

	ua, err := sig.StartUDP(*udpAddr)
	if err != nil {
		logger.Error("failed to start UDP relay", "addr", *udpAddr, "err", err)
		os.Exit(1)
	}
	logger.Info("UDP relay & mini-STUN listening", "addr", ua.String())

	httpSrv := &http.Server{
		Addr:              *httpAddr,
		Handler:           sig.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stopCleaner := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-stopCleaner:
				return
			case <-t.C:
				if n := sig.Relay().CleanupExpired(15 * time.Minute); n > 0 {
					logger.Info("cleaned expired relay sessions", "count", n)
				}
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP/WSS signaling listening", "addr", *httpAddr, "public_host", *publicHost)
		if *tlsCert != "" && *tlsKey != "" {
			errCh <- httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
		} else {
			errCh <- httpSrv.ListenAndServe()
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			logger.Error("server crashed", "err", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutting down warplink-server")
	}

	close(stopCleaner)
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	_ = sig.Close()
}
