// remotehands-put schreibt eine einzelne Datei auf einen Remote-Hands-
// Knoten - ohne FUSE-Mount. Gegenstueck zu remotehands-cat, fuer Bulk-
// Transfers (z.B. Binary-Deploys): der FUSE-Mount macht bei grossen
// Dateien ein Read-Modify-Write pro Kernel-Write-Chunk und ist dafuer
// ungeeignet, selbst nach dem Puffer-Fix in internal/fuseclient weiterhin
// nicht die effizienteste Wahl fuer einen einmaligen Bulk-Push.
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

// putChunkSize haelt jede einzelne gRPC-Nachricht deutlich unter dem
// Standard-Limit von 4MB (grpc-go MaxRecvMsgSize).
const putChunkSize = 1 << 20

func main() {
	addr := flag.String("addr", "", "Adresse des Remote-Hands-Knotens, host:port")
	token := flag.String("token", "", "Auth-Token des Knotens")
	path := flag.String("path", "", "Zielpfad der Datei auf dem Knoten, relativ zu REMOTE_HANDS_ROOT")
	file := flag.String("file", "", "Lokale Quelldatei; ohne Angabe wird von stdin gelesen")
	caCertFile := flag.String("cacert", "", "CA-Zertifikat zur TLS-Pruefung des Knotens")
	insecure := flag.Bool("insecure-skip-verify", false, "TLS-Zertifikatspruefung ueberspringen (nur zum Testen)")
	flag.Parse()

	if *addr == "" || *token == "" || *path == "" {
		log.Fatal("addr, token und path sind Pflicht")
	}
	if *caCertFile == "" && !*insecure {
		log.Fatal("entweder -cacert oder -insecure-skip-verify angeben")
	}

	var src io.Reader = os.Stdin
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			log.Fatalf("Quelldatei oeffnen: %v", err)
		}
		defer f.Close()
		src = f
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

	stream, err := client.WriteFile(ctx)
	if err != nil {
		log.Fatalf("WriteFile(%q): %v", *path, err)
	}

	buf := make([]byte, putChunkSize)
	var total int64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			final := readErr == io.EOF
			if err := stream.Send(&remotehandsv1.WriteFileChunk{Path: *path, Data: buf[:n], Final: final}); err != nil {
				log.Fatalf("WriteFile(%q): %v", *path, err)
			}
			total += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			log.Fatalf("Quelle lesen: %v", readErr)
		}
	}
	if total == 0 {
		if err := stream.Send(&remotehandsv1.WriteFileChunk{Path: *path, Final: true}); err != nil {
			log.Fatalf("WriteFile(%q): %v", *path, err)
		}
	}

	resp, err := stream.CloseAndRecv()
	if err != nil {
		log.Fatalf("WriteFile(%q): %v", *path, err)
	}
	log.Printf("%d Bytes nach %q geschrieben", resp.BytesWritten, *path)
}
