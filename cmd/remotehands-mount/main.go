// remotehands-mount laeuft auf dem PC und mountet einen Remote-Hands-Knoten
// als lokales Verzeichnis, damit normale Read/Write/Edit/Glob-Werkzeuge
// unveraendert auf dem entfernten Projekt arbeiten koennen. Der Mount wird
// an den Knotenwechsel im Projektmenue gekoppelt: starten beim Wechsel auf
// den Knoten, per Ctrl-C/SIGTERM wieder abbauen.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/52756f/ai-cloud-daemon/internal/fuseclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	addr := flag.String("addr", "", "Adresse des Remote-Hands-Knotens, host:port")
	token := flag.String("token", "", "Auth-Token des Knotens")
	mountpoint := flag.String("mount", "", "Lokaler Mountpoint")
	caCertFile := flag.String("cacert", "", "CA-Zertifikat zur TLS-Pruefung des Knotens")
	insecure := flag.Bool("insecure-skip-verify", false, "TLS-Zertifikatspruefung ueberspringen (nur zum Testen)")
	subpath := flag.String("subpath", "", "Pfad auf dem Knoten, relativ zu REMOTE_HANDS_ROOT, der als Mount-Wurzel dient (leer = REMOTE_HANDS_ROOT selbst)")
	flag.Parse()

	if *addr == "" || *token == "" || *mountpoint == "" {
		log.Fatal("addr, token und mount sind Pflicht")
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

	server, err := fuseclient.Mount(*mountpoint, client, *token, *subpath)
	if err != nil {
		log.Fatalf("Mount unter %s: %v", *mountpoint, err)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		_ = server.Unmount()
	}()

	log.Printf("gemountet: %s -> %s", *addr, *mountpoint)
	server.Wait()
}
