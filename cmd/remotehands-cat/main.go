// remotehands-cat liest eine einzelne Datei von einem Remote-Hands-Knoten
// und gibt sie auf stdout aus - ohne FUSE-Mount. Fuers Anzeigen von
// Projektmenues/Startdateien auf Verdacht, bevor sich ein voller Mount lohnt.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"io"
	"log"
	"os"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
)

func main() {
	addr := flag.String("addr", "", "Adresse des Remote-Hands-Knotens, host:port")
	token := flag.String("token", "", "Auth-Token des Knotens")
	path := flag.String("path", "", "Pfad der Datei auf dem Knoten, relativ zu REMOTE_HANDS_ROOT")
	caCertFile := flag.String("cacert", "", "CA-Zertifikat zur TLS-Pruefung des Knotens")
	insecure := flag.Bool("insecure-skip-verify", false, "TLS-Zertifikatspruefung ueberspringen (nur zum Testen)")
	flag.Parse()

	if *addr == "" || *token == "" || *path == "" {
		log.Fatal("addr, token und path sind Pflicht")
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

	stream, err := client.ReadFile(ctx, &remotehandsv1.ReadFileRequest{Path: *path})
	if err != nil {
		log.Fatalf("ReadFile(%q): %v", *path, err)
	}
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatalf("ReadFile(%q): %v", *path, err)
		}
		os.Stdout.Write(chunk.Data)
	}
}
