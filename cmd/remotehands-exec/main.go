// remotehands-exec fuehrt einen Befehl auf einem Remote-Hands-Knoten aus und
// streamt stdout/stderr live durch, gefolgt vom Exit-Code - ohne FUSE-Mount.
// Fuer Dinge wie "systemctl is-active <service>" oder andere Admin-Befehle,
// die kein Datei-I/O sind.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
)

type envFlags map[string]string

func (e envFlags) String() string { return "" }

func (e envFlags) Set(value string) error {
	key, val, ok := strings.Cut(value, "=")
	if !ok {
		return fmt.Errorf("env muss KEY=VALUE sein, bekam %q", value)
	}
	e[key] = val
	return nil
}

func main() {
	addr := flag.String("addr", "", "Adresse des Remote-Hands-Knotens, host:port")
	token := flag.String("token", "", "Auth-Token des Knotens")
	dir := flag.String("dir", "", "Arbeitsverzeichnis auf dem Knoten, relativ zu REMOTE_HANDS_ROOT")
	caCertFile := flag.String("cacert", "", "CA-Zertifikat zur TLS-Pruefung des Knotens")
	insecure := flag.Bool("insecure-skip-verify", false, "TLS-Zertifikatspruefung ueberspringen (nur zum Testen)")
	env := make(envFlags)
	flag.Var(env, "env", "Zusaetzliche Umgebungsvariable KEY=VALUE (wiederholbar)")
	flag.Parse()

	argv := flag.Args()
	if *addr == "" || *token == "" || len(argv) == 0 {
		log.Fatal("addr, token und ein Befehl (nach den Flags) sind Pflicht")
	}
	if *caCertFile == "" && !*insecure {
		log.Fatal("entweder -cacert oder -insecure-skip-verify angeben")
	}

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if *insecure {
		tlsConfig.InsecureSkipVerify = true
	} else {
		pem, err := os.ReadFile(*caCertFile)
		if err != nil {
			log.Fatalf("CA-Zertifikat lesen: %v", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			log.Fatal("CA-Zertifikat konnte nicht geparst werden")
		}
		tlsConfig.RootCAs = pool
	}

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)))
	if err != nil {
		log.Fatalf("Verbindung zu %s: %v", *addr, err)
	}
	defer conn.Close()

	client := remotehandsv1.NewRemoteHandsClient(conn)
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-remote-hands-token", *token)

	stream, err := client.ExecCommand(ctx, &remotehandsv1.ExecCommandRequest{
		WorkingDir: *dir,
		Argv:       argv,
		Env:        env,
	})
	if err != nil {
		log.Fatalf("ExecCommand(%q): %v", argv, err)
	}

	exitCode := 0
	for {
		out, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatalf("ExecCommand(%q): %v", argv, err)
		}
		switch chunk := out.Chunk.(type) {
		case *remotehandsv1.ExecOutput_StdoutChunk:
			os.Stdout.Write(chunk.StdoutChunk)
		case *remotehandsv1.ExecOutput_StderrChunk:
			os.Stderr.Write(chunk.StderrChunk)
		case *remotehandsv1.ExecOutput_Exit:
			exitCode = int(chunk.Exit.Code)
		}
	}
	os.Exit(exitCode)
}
