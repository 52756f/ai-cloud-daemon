# ARCHITECTURE.md — AI-Cloud Daemon (Remote Hands)
> Created: 2026-12-12 via architect: | Last updated: 2026-12-19
> Source: BRIEF.md + architect: conversation decisions
> ⚠️ This is the agent's constitution. Every code decision is measured against it.

---

## Project type

**Type:** API service / System-Daemon (kein UI — reiner Backend-Dienst)
**Platform:** Server-only (Linux, läuft als systemd-Dienst auf jedem verwalteten Knoten)
**Stack (locked):**
  Frontend: keines — Bedienung ausschließlich über Claude Code + Projektmenü (`/menu`)
  Backend:  Go
  Database: keine — nur Logdateien mit Rotation
  Auth:     Token-basiert + TLS + Firewall-IP-Freigabe
  Hosting:  bestehende VPS-Server (kein zusätzlicher Drittanbieter)

> Dieser Stack ist festgelegt. Kein Node/Python-Scaffold, kein Web-Framework, keine DB
> "zur Sicherheit" nachrüsten. Jede Abweichung braucht einen `change:`-Eintrag in DECISIONS.md.

---

## Folder structure

```
ai-cloud-daemon/
├── BRIEF.md
├── ARCHITECTURE.md
├── go.mod / go.sum
├── Makefile                         # build, test, lint, proto-gen Targets
├── .golangci.yml
├── proto/
│   └── remotehands/v1/
│       └── remotehands.proto        # gRPC-Vertrag: FileOps + Exec
├── gen/
│   └── remotehands/v1/              # generierter Protobuf/gRPC-Code (nie von Hand editieren)
├── cmd/
│   ├── remotehands/
│   │   └── main.go                  # Knoten-seitig: Config laden, TLS, Server starten
│   ├── remotehands-mount/
│   │   └── main.go                  # PC-seitig: FUSE-Mount gegen einen Knoten (oder Unterpfad) aufbauen
│   ├── remotehands-cat/
│   │   └── main.go                  # PC-seitig: einzelne Datei per RPC lesen, ohne Mount (fürs Anzeigen von Registries/Startdateien)
│   ├── remotehands-put/
│   │   └── main.go                  # PC-seitig: einzelne Datei (stdin oder -file) per RPC schreiben, ohne Mount — für Bulk-Transfers/Binary-Deploys
│   └── remotehands-exec/
│       └── main.go                  # PC-seitig: Befehl per RPC ausführen, stdout/stderr/Exit-Code streamen, ohne Mount
├── internal/
│   ├── config/        config.go     # Env/Flags: Token, Zertifikatspfade, Projekt-Wurzelverzeichnis
│   ├── authn/          token.go     # Token-Prüfung als gRPC-Interceptor
│   ├── guard/
│   │   ├── path.go                  # Pfad-Traversal-/Symlink-Escape-Schutz, Root-Scoping
│   │   └── exec.go                  # Befehls-Allowlist/Scope-Prüfung
│   ├── fileops/
│   │   ├── service.go               # Kernlogik: lesen/schreiben/auflisten
│   │   └── service_test.go
│   ├── execrunner/
│   │   ├── service.go               # Kernlogik: Befehlsausführung, Streaming stdout/stderr
│   │   └── service_test.go
│   ├── rpcserver/
│   │   ├── server.go                # gRPC-Service-Implementierung — dünn, delegiert nur
│   │   └── server_test.go           # Integrationstest: echter Server, echtes Temp-Verzeichnis
│   ├── fuseclient/
│   │   ├── fuseclient.go            # PC-seitig: FUSE-Knoten, bildet Stat/ListDir/Read/WriteFile ab; Write/Setattr puffern pro Handle im Speicher, ein Remote-WriteFile erst bei Flush/Release
│   │   └── fuseclient_test.go       # Integrationstest: echter FUSE-Mount gegen echten rpcserver
│   └── logging/
│       └── token_id.go              # nicht umkehrbarer Token-Fingerabdruck fürs Logging
└── deploy/
    ├── remotehands.service          # systemd-Unit-Datei
    └── remotehands.env.example
```

**Rules:**
- Jedes `internal/*`-Paket hat genau eine Verantwortung. `rpcserver` enthält keine Geschäftslogik, nur Transport + Aufruf von `fileops`/`execrunner`.
- `guard/` wird von `fileops` und `execrunner` IMMER vor jeder Operation aufgerufen — nie optional, nie "weil der Request schon authentifiziert ist".
- Generierter Code in `gen/` wird nie von Hand bearbeitet, nur über `make proto` neu erzeugt.
- Kein Paket importiert `internal/rpcserver` — die Abhängigkeitsrichtung geht nur von außen (Transport) nach innen (Kernlogik), nie umgekehrt.
- `fuseclient` kennt nur den gRPC-Client (`remotehandsv1.RemoteHandsClient`), nie `rpcserver`/`fileops`/`execrunner` direkt — er läuft PC-seitig, der Knoten ist für ihn nur ein Netzwerk-Peer.

---

## Naming conventions (Go)

| Type | Convention | Example |
|------|-----------|---------|
| Pakete | kurz, lowercase, kein Unterstrich | `fileops`, `guard` |
| Dateien | lowercase, snake_case bei Mehrwort | `token.go`, `service_test.go` |
| Exportierte Funktionen/Typen | PascalCase | `func ReadFile(...)`, `type Guard struct` |
| Unexportierte Funktionen/Variablen | camelCase | `func resolvePath(...)` |
| Fehler-Sentinels | `Err`-Präfix | `var ErrPathEscapesRoot = errors.New(...)` |
| Konstanten | PascalCase oder SCREAMING_SNAKE je nach Sichtbarkeit | `MaxRequestSize` |
| gRPC-Methoden (proto) | PascalCase, Ressource zuerst | `ReadFile`, `ExecCommand`, `WatchExec` |
| systemd-Unit | kebab-case | `remote-hands.service` |

---

## Backend patterns

**API-Stil:** gRPC (Protobuf), nicht REST/JSON — Begründung: natives bidirektionales Streaming für laufende `stdout`/`stderr` bei langen Befehlen und für Datei-Chunks im FUSE-Backend; eingebautes TLS; typisierte Verträge statt loser JSON-Strukturen.

**Schichtstruktur:**
```
rpcserver (gRPC-Handler)  → nur Transport + Interceptor-Auth, ruft Core-Services
    ↓
guard (Sicherheitsgrenzen) → Pfad-/Befehls-Validierung, VOR jeder Operation
    ↓
fileops / execrunner (Core) → eigentliche Logik, kennt kein gRPC, reiner Go-Code
```

**Rules:**
- Jede eingehende Anfrage durchläuft zuerst den Auth-Interceptor (Token-Prüfung), dann `guard`, erst dann die Kernlogik.
- Fehler laufen als Go `error` durch alle Schichten und werden erst in `rpcserver` in gRPC-`status`-Codes übersetzt (`status.WithDetails`, keine eigene JSON-Fehlerhülle).
- Strukturierte Logs (nicht `fmt.Println`) für jede Operation: Knoten, Token-ID (nicht der Token selbst), Operation, Pfad/Befehl, Ergebnis, Dauer.
- Jede Datei-/Exec-Operation ist pro Knoten serialisiert (v1: eine aktive Aufgabe gleichzeitig, siehe Risiko in BRIEF.md) — keine parallele Verarbeitung auf demselben Projektverzeichnis ohne Warteschlange.

---

## Security boundaries (projektspezifisch — zentral statt optional)

Der Exec-Endpoint kann im Kern beliebige Befehle ausführen — das ist das größte Risiko im Brief. Deshalb:

- **Root-Scoping:** Jede Datei-Operation wird gegen ein festes `REMOTE_HANDS_ROOT`-Wurzelverzeichnis aufgelöst (`filepath.Abs` + Präfix-Prüfung). Kein `..`-Escape, keine Symlink-Ausbrüche ohne Prüfung. `REMOTE_HANDS_ROOT=/` ist zulässig (macht das Scoping effektiv zu einem No-op) — bewusste Entscheidung pro Knoten, siehe Decisions-Log.
- **Root-Betrieb ist die Standard-Empfehlung, keine harte Vorgabe:** Empfohlen ist ein dedizierter Service-User mit minimalen Rechten (systemd `User=`, `ProtectSystem=strict` o.ä.). Ein Betreiber kann sich für einen einzelnen Knoten bewusst dagegen entscheiden (z. B. `User=root` + `REMOTE_HANDS_ROOT=/`, um echte Projektordner an beliebigen Systempfaden zu erreichen) — dann trägt dieser Knoten das volle Risiko eines Daemon-Bugs mit Root-Rechten. Muss im Decisions-Log stehen, nicht stillschweigend abweichen.
- **Befehls-Scope statt freier Shell:** `execrunner` bekommt Programm + Argumente strukturiert (kein `sh -c "<string>"` mit Nutzer-Eingabe), wo möglich. Wo ein Shell-String nötig ist, läuft er durch `guard/exec.go`.
- **Mount-Lebenszyklus:** Der FUSE-Mount (PC-seitig, nutzt dieselbe Token+TLS-Verbindung) wird an den Knotenwechsel im Projektmenü gekoppelt und mit Timeout/Force-Unmount-Fallback versehen — kein dauerhaft offener Mount. Zusätzlich: der Mount wird nie gegen die ganze Knoten-Wurzel aufgebaut, sondern erst bei Auswahl eines konkreten Unterprojekts gezielt auf dessen Pfad beschränkt (`-subpath`) — sonst erzeugt jeder `ls -la` auf der Wurzel einen Stat-RPC-Roundtrip pro Eintrag. Reines Anzeigen (Registry, Startdatei) läuft ohne jeden Mount über `remotehands-cat`.

---

## Testing philosophy

**What gets tested:**

| Type | Scope | Tool | When |
|------|-------|------|------|
| Unit | `guard` (Pfad-/Befehls-Validierung), `authn` (Token-Prüfung) | `go test` | Jede Logik-Änderung |
| Integration | gRPC-Service Ende-zu-Ende gegen echtes Temp-Verzeichnis (Datei-I/O + Exec) | `go test` (`internal/rpcserver`) | Jeder Backend-Task — das ist der sicherheitskritische Kern |
| E2E (manuell) | Echter Lauf gegen eine echte VPS über das Projektmenü | manuell | Bei Bedarf, kein Automatisierungsdruck für v1 |

**Rules:**
- Jede neue `guard`-Regel bekommt einen Test, der genau den Angriffsfall abdeckt (z. B. `../../etc/passwd`, Symlink-Ausbruch).
- Integrationstests laufen gegen ein frisches `t.TempDir()`, nie gegen echte Produktionspfade.
- Kein Test, der echtes Netzwerk/eine echte VPS braucht, läuft automatisiert — das bleibt manuelles E2E.

---

## Code quality

**Linter:** `golangci-lint` (inkl. `govet`, `staticcheck`, `errcheck`)
**Formatter:** `gofmt` / `goimports` — Standardformat, keine Diskussion über Stil
**Git-Konventionen:**
- Conventional Commits: `feat(remotehands)`, `fix(guard)`, `docs(architecture)` …
- Doc-Commits (BRIEF.md, ARCHITECTURE.md) immer getrennt von Code-Commits
- Pre-Commit: `gofmt -l .` (leer), `go vet ./...`, `golangci-lint run`, `go test ./...` — alle müssen grün sein

**Dependencies:**
- Exakte Versionen in `go.mod`, `go.sum` committed
- `govulncheck ./...` vor jedem Release/größeren Commit
- Minimale externe Abhängigkeiten — Standardbibliothek bevorzugt, gRPC/Protobuf als bewusste Ausnahme

---

## The O'Reilly principles (enforced by review:)

**Spec before code** — kein Task startet ohne Abnahmekriterien in FEATURE_TASKS.md.
**Context preservation** — CLAUDE.md, ARCHITECTURE.md, TASKS.md jede Session lesen.
**Incremental progress** — ein Task nach dem anderen. Bestätigen → bauen → verifizieren → committen.
**Drift prevention** — jede Abweichung von diesem Dokument in DECISIONS.md protokolliert.

---

## Never list

- [ ] Secrets/Tokens im Code oder Git-Repo (immer Env/Config außerhalb des Repos)
- [ ] Datei-Operation ohne vorherige `guard`-Prüfung
- [ ] Befehlsausführung ohne Allowlist-/Scope-Prüfung durch `guard/exec.go`
- [ ] Business-Logik im gRPC-Handler (`rpcserver`) — gehört in `fileops`/`execrunner`
- [ ] `panic` in Produktionscode außerhalb von `main()` — Fehler immer als `error` zurückgeben
- [ ] Ungeprüfte/ungepinnte Abhängigkeiten ohne `go.sum`-Commit
- [ ] Daemon-Prozess, der als `root` läuft, OHNE diese Abweichung im Decisions-Log zu begründen (siehe Security boundaries)
- [ ] FUSE-Mount ohne Kopplung an den Knotenwechsel-Lifecycle (dauerhaft offener Mount)
- [ ] FUSE-Mount gegen die ganze Knoten-Wurzel, wenn nur ein Unterprojekt gebraucht wird (immer `-subpath` verwenden, sobald ein konkretes Projekt gewählt ist)

---

## Architecture decisions log

| Decision | Choice | Reason | Date |
|----------|--------|--------|------|
| RPC-Stil | gRPC statt REST/JSON | Natives bidirektionales Streaming für Exec-Output und Datei-Chunks, eingebautes TLS | 2026-12-12 |
| Schichtstruktur | `rpcserver` → `guard` → `fileops`/`execrunner` | Sicherheitsgrenzen zentral, Kernlogik transport-unabhängig testbar | 2026-12-12 |
| Fehlerformat | gRPC `status`-Codes statt eigener JSON-Hülle | gRPC-nativer Weg, keine doppelte Konvention | 2026-12-12 |
| Dateizugriff PC-seitig | FUSE-Mount über Remote-Hands-Kanal statt NFS | Eine Sicherheitsstrecke (Token+TLS) statt zwei separate Protokolle | 2026-12-12 |
| Nebenläufigkeit v1 | Eine aktive Aufgabe pro Knoten, Rest in Warteschlange | Vermeidet korrumpierte parallele Zugriffe auf dasselbe Projektverzeichnis | 2026-12-12 |
| FUSE-Bibliothek | `github.com/hanwen/go-fuse/v2` statt eigenem `/dev/fuse`-Protokoll | Ausgereift, aktiv gepflegt — ein FUSE-Treiber von Hand wäre weit außerhalb von "minimaler Code" | 2026-12-12 |
| Write über FUSE | Read-Modify-Write der ganzen Datei bei jedem `Write`/`Setattr(size)` | `WriteFile`-RPC kennt nur "ganze Datei setzen", kein Offset-Patch auf dem Server — für v1-Dateigrößen (Code/Config) ausreichend performant | 2026-12-12 |
| **Überholt am 2026-12-19**: Write über FUSE gepuffert statt pro Chunk Read-Modify-Write | Jedes `Open` liefert ein `fileHandle` mit Inhalts-Puffer; `Write`/`Setattr(size)` ändern nur den Puffer, ein einziges Remote-`WriteFile` passiert erst bei `Flush`/`Release`. Zusätzlich: `WriteFile`/`ReadFile` senden jetzt wirklich in ≤1MB-Chunks über mehrere Nachrichten statt alles in einer — vorher scheiterte jede Datei über dem gRPC-Default-Limit von 4MB unabhängig vom Puffer-Fix | Die "ausreichend performant für Code/Config"-Annahme oben hielt nicht: beim 17MB-Windows-Deploy (siehe Changelog 2026-12-14) und beim 9,5MB-`qe`-Binary-Deploy (2026-12-19) blieb der Mount bei grossen Dateien O(n²)-haft hängen bzw. scheiterte am Message-Limit — beide Male musste auf `scp`/eine neue dedizierte RPC ausgewichen werden, statt dass der Mount selbst funktionierte | 2026-12-19 |
| `cmd/remotehands-put` ergänzt | Analog zu `remotehands-cat`, aber für Schreiben: liest stdin oder `-file` in 1MB-Chunks, schickt sie per `WriteFile`-RPC, ohne Mount | Für einmalige Bulk-Transfers (Binary-Deploys) ist selbst der gepufferte FUSE-Mount nicht die effizienteste Wahl — ein dedizierter CLI-Weg (gleiche Rolle wie `remotehands-cat` fürs Lesen) ist einfacher und schneller als ein Mount+`cp` für einen einzelnen Datei-Push | 2026-12-19 |
| Rename/Remove-RPCs | Nachtraeglich ergaenzt (`Rename`, `Remove`) | Beim ersten echten VPS-Knoten gefunden: atomare Writes per Temp-Datei+Rename schlugen mit ENOTSUP fehl; `rm` ohne `NodeUnlinker`/`NodeRmdirer` meldete stillen Fake-Erfolg (go-fuse-Default) statt zu loeschen — beides reale Luecken im v1-Scope, nicht erst in Tests gefunden | 2026-12-12 |
| `REMOTE_HANDS_ROOT=/` + `User=root` für abf24 | Bewusste Abweichung vom Standard-Hardening für diesen Knoten | Projekte auf abf24 liegen an echten, verschiedenen Systempfaden (`/opt/*`, `/root/*`, `/home/doxi99/*`, `/var/www/*`) statt unter einem gemeinsamen Projekt-Root — ein fester Root hätte die meisten davon unerreichbar gemacht. Nutzer wollte ausdrücklich keine zusätzlichen Zugriffsmauern für diesen Knoten; trägt das Root-Risiko bewusst | 2026-12-12 |
| Mount nur bei Bedarf, pro Unterprojekt (`-subpath`) statt Vollmount der Wurzel | `remotehands-cat` fürs Anzeigen (keine RPC-Kosten pro Verzeichniseintrag), FUSE-Mount erst nach Auswahl eines Unterprojekts, gezielt auf dessen Pfad beschränkt | Ein Mount von `/` zeigte zwar alles, aber `ls -la` brauchte wegen fehlender Readdirplus-Unterstuetzung einen Stat-RPC pro Eintrag — bei ~26+ Eintraegen spuerbar langsam, und fast nie wird mehr als ein Projektordner gleichzeitig gebraucht | 2026-12-12 |
| Windows-Knoten: NSSM statt eigenem Windows-Service-Code | `cmd/remotehands` bleibt unveraendert (`GOOS=windows GOARCH=amd64 go build` reicht), NSSM (`deploy/nssm.exe`-Download) wrapped die Exe als Dienst, analog zur Rolle von systemd auf Linux | Kein Linux-spezifischer Code im Daemon selbst (reines Go/TLS/gRPC) — ein eigener Windows-Service-Wrapper (`golang.org/x/sys/windows/svc`) waere Code nur fuer einen einzigen Knotentyp, widerspricht "minimaler Code"; NSSM ist Standard-Tooling, keine Aenderung an der Kernlogik | 2026-12-14 |
| Windows-Knoten: `REMOTE_HANDS_ROOT=C:\` + Dienst als `LocalSystem` | Analog zur abf24/vpsone-Entscheidung (volle Root, kein Scoping) | Noch keine definierten Projektpfade auf frischer Windows-VM; `guard`/`fileops` sind reiner `path/filepath`-Code, funktioniert unter Windows genauso wie unter Linux (os-abhaengiges Separator-Handling kommt von Go selbst) | 2026-12-14 |
| Windows-Bootstrap: einmalig OpenSSH Server + Public Key, kein qemu-guest-agent | Erste Dateien/Befehle auf einer frischen Windows-VM ohne jeden bestehenden Zugang kamen per `scp`/`ssh` rein (User aktiviert OpenSSH-Server + traegt Public Key in `administrators_authorized_keys` ein, da Zielkonto Admin ist) | qemu-guest-agent haette denselben Netzwerk-Umweg gespart, aber die VM hatte keine virtio-Treiber (Disks liefen auf SATA) — ein ISO-Attach waere eine zusaetzliche Aenderung an einer Kunden-Produktiv-VM gewesen; OpenSSH ist eine Windows-Bordfunktion, kein Zusatzgeraet | 2026-12-14 |

---

## Changelog

> 2026-12-19 — FUSE-Write-O(n²)-Bug behoben, gemeldet beim Deploy des `qe`-Binaries (9,5MB) auf abf24/vpsone: jeder einzelne `Write()`-Aufruf (ein FUSE-Chunk vom Kernel, typischerweise 128KB-1MB) las die komplette Remote-Datei neu und schrieb sie komplett zurück — quadratisch langsam, bei 5MB schon >30s, bei 9,5MB praktisch unendlich. Root Cause war damit derselbe wie beim 17MB-Windows-Exe-Deploy vom 2026-12-14 (dort nur mit `scp` umgangen, nicht behoben). Fix in `internal/fuseclient/fuseclient.go`: neuer `fileHandle`-Typ puffert den Inhalt eines offenen Handles im Speicher; `Write`/`Setattr(size)` ändern nur den Puffer, `Flush`/`Release` schreiben genau einmal zurück (`Getattr`/`Read` lesen bei offenem Handle ebenfalls aus dem Puffer, sonst wären Lesevorgänge vor dem ersten Flush inkonsistent). Dabei zweiten, verwandten Bug gefunden: `WriteFile`/`ReadFile` schickten den gesamten Inhalt immer in EINER gRPC-Nachricht, trotz eigentlich dafür vorgesehenem Chunk-Protokoll (`WriteFileChunk`/`ReadFileChunk`) — über dem gRPC-Default-Limit von 4MB scheiterte das unabhängig vom Puffer-Fix. Beide Seiten jetzt in ≤1MB-Chunks über mehrere Nachrichten (`fuseclient.writeFull`, `rpcserver.Server.ReadFile`). Zusätzlich `cmd/remotehands-put` ergänzt (Gegenstück zu `remotehands-cat`, schreibt stdin/`-file` in Chunks per RPC ohne Mount) — für einmalige Bulk-Transfers die direktere Wahl. Regressionstests: `TestMount_LargeSequentialWriteDoesNotRereadOrRewritePerChunk` (zählt RPC-Aufrufe über einen `countingClient`-Wrapper, beweist konstanten statt mit der Dateigröße skalierenden Aufwand), `TestServer_ReadFile_SplitsLargeFilesIntoMultipleChunks`. End-to-End gegen den echten abf24-Knoten verifiziert: das reale 9,5MB-`qe`-Binary kam über `remotehands-put` in 71s an (SHA-256 identisch, Binary lief), während es über den (jetzt reparierten) Mount vorher nie fertig wurde.
> 2026-12-14 — Erster Windows-Knoten (`win11-x`, Windows-11-VM, Gast auf `vm-schoisengeier`) eingerichtet. `cmd/remotehands` unveraendert nach `GOOS=windows GOARCH=amd64` cross-kompiliert (keine Code-Aenderung noetig — reines Go/TLS/gRPC). Als Windows-Dienst via NSSM installiert (`AppEnvironmentExtra` statt systemd-`EnvironmentFile`), `REMOTE_HANDS_ROOT=C:\`, laeuft als `LocalSystem`. Bootstrap-Problem (frische VM ohne jeden bestehenden Zugang, nur SPICE-Konsole lokal am Host): User aktivierte OpenSSH Server in der VM selbst, Public Key in `administrators_authorized_keys` eingetragen (Konto ist Admin → Windows-OpenSSH ignoriert die normale `authorized_keys`, verlangt diese Datei mit exklusiven ACLs nur fuer `SYSTEM`+`Administratoren`, sonst stille Ablehnung ohne Fehlermeldung am Client). Binary/Zertifikat/NSSM per `scp` uebertragen (der FUSE-Mount war fuer die 17 MB grosse Exe ungeeignet — Architecture-Log "Write ueber FUSE" gilt fuer Code/Config, nicht fuer Binaries: `cp`/`dd` ueber den Mount blieb bei O(n²)-Verhalten haengen, `scp` direkt uebers Netz war sofort fertig). `cmd/remotehands-exec` hat kein stdin — Dateien mit eingebetteten Anfuehrungszeichen (z.B. die Knoten-`projects.json`) brauchten `powershell -EncodedCommand` (Base64/UTF-16LE) statt `cmd /c echo …`, weil Go's eigenes Windows-Escaping (MSVCRT-Konvention: `\"`) nicht zu `cmd.exe`s eigener Ad-hoc-Parsing passt. Registriert in `/home/franz/projects.json` unter der Schoisengeier-Gruppe, Port 8445 (naechster freier Port auf derselben oeffentlichen Adresse wie vmhost 8443 / vps-mail 8444) — Endian-Portweiterleitung auf `10.10.15.62:8443` noch vom Nutzer einzurichten, bisher nur per SSH-Tunnel getestet.
> 2026-12-12 — `cmd/remotehands-exec` ergänzt: CLI-Wrapper für den `ExecCommand`-RPC, analog zu `remotehands-cat` fürs Datei-Lesen. Streamt stdout/stderr live durch und beendet sich mit dem echten Exit-Code des Remote-Befehls. Grund: Admin-Checks wie `systemctl is-active <service>` auf einem Knoten hatten bisher keinen CLI-Weg, nur Datei-I/O über Mount/`remotehands-cat`.
> 2026-12-12 — Guard-Bug gefunden und behoben: `withinRoot` haengte `root+Separator` blind an, bei `root="/"` ergab das `"//"`, worauf JEDER Pfad als "escape" abgelehnt wurde (gefunden beim Testen mit `REMOTE_HANDS_ROOT=/`, `Stat` schlug fuer jeden Eintrag fehl). Fix: Separator nur anhaengen, wenn nicht schon vorhanden. Danach grundlegend umgebaut: statt die ganze Knoten-Wurzel zu mounten (langsam, siehe Decisions-Log) mounten `fuseclient`/`remotehands-mount` jetzt wahlweise nur einen Unterpfad (`-subpath`); neues `cmd/remotehands-cat` liest einzelne Dateien per RPC ohne jeden Mount. `menu.md` kennt jetzt verschachtelte Knoten-Registries: Node-Projekte zeigen beim Öffnen nur ihre eigene `projects.json` per `remotehands-cat`, gemountet wird erst bei Auswahl eines konkreten Unterprojekts, gezielt auf dessen Pfad.
> 2026-12-12 — Erster echter VPS-Knoten (`abf24.net`) über das Projektmenü registriert. Dabei zwei reale Lücken im FUSE-Mount gefunden und behoben: `Rename`-RPC ergänzt (atomare Writes per Temp-Datei+Rename schlugen mit ENOTSUP fehl) und `Remove`-RPC ergänzt (`rm` meldete ohne `NodeUnlinker`/`NodeRmdirer` stillen Fake-Erfolg statt zu löschen — go-fuse-Default). `deploy/node-mount.sh` ergänzt (Mount-Lifecycle: idempotent, Timeout, Force-Unmount-Fallback, real mit offenem Filehandle getestet). `menu.md` (Projektmenü) kennt jetzt das Feld `node` und koppelt Mount/Unmount an den Knotenwechsel.
> 2026-12-12 — Symlink-Escape-Schutz in `guard.ResolvePath` nachgezogen (echte Symlink-Fixtures via `t.TempDir()`); `internal/fuseclient` + `cmd/remotehands-mount` ergänzt (FUSE-Mount PC-seitig, Lookup/Readdir/Getattr/Read/Write/Create/Setattr auf die bestehenden RPCs abgebildet, End-to-End mit echtem Mount gegen echten Server verifiziert).
> ⚠️ 2026-12-12 — ARCHITECTURE.md erstmals erstellt (architect:), basierend auf BRIEF.md.
