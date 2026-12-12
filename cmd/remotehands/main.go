// Remote Hands laeuft auf jedem verwalteten Rechner und fuehrt dort aus,
// was die zentrale Claude-Code-Session auf dem PC anweist - Dateizugriff
// und Befehlsausfuehrung, root-beschraenkt. Enthaelt selbst keine
// Claude-Instanz.
package main

import (
	"crypto/tls"
	"log/slog"
	"net"
	"os"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/52756f/ai-cloud-daemon/internal/authn"
	"github.com/52756f/ai-cloud-daemon/internal/config"
	"github.com/52756f/ai-cloud-daemon/internal/execrunner"
	"github.com/52756f/ai-cloud-daemon/internal/fileops"
	"github.com/52756f/ai-cloud-daemon/internal/logging"
	"github.com/52756f/ai-cloud-daemon/internal/rpcserver"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error("config error", "error", err)
		os.Exit(1)
	}

	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		logger.Error("failed to load TLS certificate", "error", err)
		os.Exit(1)
	}

	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})

	grpcServer := grpc.NewServer(
		grpc.Creds(creds),
		grpc.UnaryInterceptor(authn.UnaryInterceptor(cfg.Token)),
		grpc.StreamInterceptor(authn.StreamInterceptor(cfg.Token)),
	)

	server := rpcserver.New(fileops.New(cfg.Root), execrunner.New(cfg.Root))
	remotehandsv1.RegisterRemoteHandsServer(grpcServer, server)

	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		logger.Error("failed to listen", "addr", cfg.Addr, "error", err)
		os.Exit(1)
	}

	logger.Info("remote hands starting",
		"addr", cfg.Addr,
		"root", cfg.Root,
		"token_id", logging.TokenID(cfg.Token),
	)

	if err := grpcServer.Serve(lis); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
