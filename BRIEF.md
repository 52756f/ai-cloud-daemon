# BRIEF.md
> Created: 2026-12-12 via brainstorm: | Path: Personal | Complexity: M
> Projektname: AI-Cloud Daemon | Daemon-Name: **Remote Hands** — läuft lokal auf jedem Knoten und führt dort aus, was die zentrale Session anweist, so wie ein Techniker vor Ort im Rechenzentrum.

---

## Problem

**The problem:**
Franz betreibt einen PC und mehrere VPS-Server (aktuell 2, aber erweiterbar), und Claude Code kann/soll von der zentralen CLI-Session auf dem PC aus keine SSH-Logins zu diesen Servern initiieren – dadurch gibt es keine Möglichkeit, mehrere Server zentral und automatisiert aus einer einzigen Claude-Session heraus zu programmieren oder zu steuern.

**Current workaround:**
Mehrere offene Terminals/SSH-Sessions parallel, manuelle SSH-Key-Verwaltung pro Server, manuelles Abgleichen von Skills/Konfiguration zwischen den Maschinen.

**Why the workaround fails:**
Ständiger Kontextwechsel zwischen Terminals, SSH-Keys müssen gepflegt werden, Skills/Config laufen auf den Maschinen auseinander – Claude kann nicht direkt und nahtlos auf den entfernten Maschinen mitarbeiten.

---

## User

**Primary user:**
Franz selbst – Betreiber von PC + mehreren VPS-Servern, der Claude Code zentral von seinem PC aus für Arbeit auf allen Maschinen nutzen will. Architektur soll von Anfang an spätere Team-Nutzung (mehrere Personen greifen auf dieselben Knoten zu) nicht ausschließen.

**Usage frequency and context:**
Der Befehlsdaemon läuft dauerhaft im Hintergrund auf jedem verwalteten Rechner. Genutzt wird er sowohl für kurze Einzelbefehle als auch für vollständige, mehrstufige Coding-Sessions. Die Auswahl des Zielknotens erfolgt über das bestehende Projektmenü (`/menu`, `/home/franz/projects.json`).

**Building for:**
[x] Myself only (v1)
[ ] Others (not me)
[ ] Both
(Architektur hält die Tür für Team-Zugriff in v2 offen, siehe Non-Goals)

---

## Core value

**The one thing:**
Die eine zentrale Claude-Code-Instanz auf dem PC arbeitet auf jedem registrierten Rechner genauso, als wäre dessen Dateisystem und Shell lokal – ohne dass pro Sitzung ein Login, SSH-Key-Verwaltung oder ein manueller Abgleichschritt nötig ist, und ohne dass auf dem Zielrechner selbst eine eigene Claude-Instanz läuft.

**Architekturentscheidung (wichtig, geändert gegenüber erster Fassung):**
Claude läuft **nur einmal, zentral auf dem PC**, unter Franz' normalem Abo-Login. Remote Hands auf den Knoten ist reine Mechanik — liest/schreibt Dateien und führt Befehle entfernt aus, trifft selbst keine KI-Entscheidungen und braucht keine eigene Anthropic-Authentifizierung. Das macht die Knoten komplett unabhängig von Claude-Lizenz-/ToS-Fragen; die einzige Claude-Nutzung bleibt die gewohnte, individuelle PC-Session.

**How we'll know it's working:**
Franz wechselt im Projektmenü auf einen Remote-Knoten (z. B. VPS1) und die eine Claude-Session auf dem PC arbeitet dort sofort – liest/schreibt Dateien, führt Befehle aus –, ohne vorheriges manuelles Setup, ohne mehrere offene SSH-Terminals, ohne SSH-Key-Verwaltung im laufenden Betrieb.

---

## Features — v1

**In scope (v1):**
| Feature | Why it serves core value |
|---------|------------------------|
| Remote Hands Daemon (Go) | Läuft dauerhaft auf jedem verwalteten Rechner, bietet eine schlanke authentifizierte RPC-Schnittstelle für Datei-I/O (lesen/schreiben/auflisten) und Befehlsausführung (Shell-Befehl inkl. Arbeitsverzeichnis, liefert stdout/stderr/exit-code zurück). Enthält selbst keine Claude-Instanz. Ohne diesen Kern gibt es keine Remote-Steuerung. |
| Knoten-Registry (verzahnt mit `projects.json`) | Zentrale Liste aller verwalteten Rechner (Name, Adresse, Auth-Referenz) macht Knoten im bestehenden Projektmenü wählbar. |
| FUSE-Mount über Remote Hands | Beim Wechsel auf einen Remote-Knoten im Projektmenü wird ein lokaler FUSE-Mount aufgebaut, der Datei-I/O transparent über denselben authentifizierten Token+TLS-Kanal von Remote Hands abwickelt (kein zweites Protokoll wie NFS nötig). Claudes normale Read/Write/Edit/Glob-Tools funktionieren dadurch unverändert. Mount wird nach Abschluss der Arbeit wieder abgebaut – minimiert das Zeitfenster der Verbindung. Installationen/Befehle laufen NICHT über den Mount, sondern über den separaten Exec-Kanal des Daemons direkt auf dem Zielserver (ein Mount liefert nur Dateizugriff, keine Befehlsausführung in der richtigen Umgebung). |
| Auth ohne SSH im laufenden Betrieb (Token + TLS + Firewall-IP-Freigabe) | Sichert den Daemon ab, ohne dass im laufenden Betrieb SSH-Keys verwaltet werden müssen. |
| Architektonisch mehrbenutzerfähig angelegt | Da Remote Hands keine Claude-Identität braucht, können mehrere Personen mit je eigener, separater Claude-Code-Session auf denselben Knoten zugreifen, ohne Lizenz-/ToS-Konflikt — Auth-Modell muss nur mehrere Tokens parallel zulassen. |

**Navigation structure:**
`/menu` zeigt lokale Projekte und Remote-Knoten gemeinsam in einer Liste. Remote-Einträge tragen `type: remote` sowie Adresse/Auth-Referenz. Wählt Franz einen Remote-Knoten, leitet die aktuelle Session nachfolgende Arbeit automatisch an dessen Daemon weiter.

**Deferred to v2:**
- Volle Mehrbenutzer-Verwaltung (Rollen, Rechte, Audit-Log pro Person) — v1 braucht nur Franz, Architektur hält die Tür offen
- Bedarfsgesteuerter Skill-/Config-Sync — entfällt durch die Architekturänderung: Skills liegen nur noch lokal beim einzigen Claude auf dem PC, kein Abgleich über Knoten mehr nötig (siehe Non-Goals)

**Non-goals (v1 explicitly does NOT include):**
- Keine eigenständige Claude-Ausführung oder -Authentifizierung auf den Zielservern — alle KI-Entscheidungen laufen zentral auf dem PC, Knoten sind reine Ausführungsmechanik
- Kein Web-Dashboard/GUI — bleibt CLI über Claude Code + Projektmenü
- Keine Rechteverwaltung/Rollen/Audit-Log pro Nutzer — Team-Zugriff kommt erst in v2
- Kein automatisches Failover, falls ein Knoten offline ist — wird als "nicht erreichbar" gemeldet
- Kein Fallback auf SSH oder andere Fernzugriffswege — ausschließlich der eigene Remote Hands Daemon

---

## UI direction

**Platform:** CLI only (kein Browser-/App-UI)
**Session type:** Both — kurze Einzelbefehle und vollständige mehrstufige Coding-Sessions
**Feel:** nahtlos / unsichtbar
**UI references:** entfällt (kein grafisches UI)
**Direction:** Der Wechsel auf einen Remote-Knoten im Projektmenü fühlt sich in der Bedienung identisch an wie lokales Arbeiten — kein sichtbarer Unterschied im Workflow.

---

## Tech stack

**Recommended stack:**
| Layer | Choice | Reason |
|-------|--------|--------|
| Frontend | keines — reines CLI über Claude Code | Kein GUI gewünscht, Projektmenü ist die Oberfläche |
| Backend | Go | Nutzerwunsch; passt zu bestehendem `gogin`-Projekt; einfache statische Binaries für Deployment als Daemon |
| Database | keine — Logdateien mit Rotation | v1 braucht keine dauerhafte Ergebnisspeicherung, nur Betriebslogs |
| Auth | Token-basiert + TLS + Firewall-IP-Freigabe | Nutzerentscheidung: kein Drittanbieter-VPN, mehrschichtige Absicherung ohne SSH im laufenden Betrieb |
| Hosting | bestehende VPS-Server | Keine zusätzliche Infrastruktur nötig |

**Third-party services:**
- (keine — Tailscale/WireGuard wurden explizit abgelehnt)

**User accounts required:** No (tokenbasiert, nicht personenbezogen in v1)
**Data persistence:** Logs mit Rotation, keine langfristige Ergebnis-Speicherung

---

## Constraints

**Timeline:** Kein fester Zeitrahmen — Schritt für Schritt, Tempo ist dem Nutzer unwichtig
**Infrastructure budget:** Keine zusätzlichen Kosten — nutzt ausschließlich bestehende VPS, keine Drittanbieter-Dienste
**Platform requirements:** Linux-Server (Remote Hands als Go-Binary/systemd-Dienst auf jedem Knoten); Claude Code läuft nur auf dem PC, nicht auf den Knoten
**Compliance:** None

---

## Risks

| Risk | Implication | Mitigation |
|------|-------------|------------|
| Remote-Exec-Endpoint ist im Kern ein Werkzeug, das beliebige Befehle entfernt ausführen kann | Bricht die Auth (Token/TLS/Firewall), hat ein Angreifer direkten Shell-Zugriff auf dem Server | Strikte Scope-Einschränkung (kein root, feste Arbeitsverzeichnisse, ggf. Befehls-Allowlist), zusätzlich zu Token+TLS+Firewall-IP |
| FUSE-Mount wird bei Absturz/Netzwerkabbruch nicht sauber abgebaut (hängender Mount, Stale-Handles) | Blockiert ggf. den lokalen Pfad oder täuscht Dateizugriff vor, der nicht mehr funktioniert | Mount-Lebenszyklus fest an den Knoten-Wechsel im Projektmenü koppeln, mit Timeout und Force-Unmount-Fallback beim nächsten Wechsel |
| Mehrere gleichzeitige Befehle auf demselben Knoten könnten sich gegenseitig stören (z. B. zwei Schreibzugriffe auf dieselbe Datei) | Seltene, schwer reproduzierbare Fehler bei parallelen Aufgaben im selben Projektkontext | v1: pro Knoten nur eine aktive Aufgabe gleichzeitig, weitere Anfragen in Warteschlange |
| PC-seitig dynamische IP | Könnte Firewall-Freigabe am Zielserver brechen, wenn sie sich ändert | Bereits gelöst: IP-Block wird am Zielserver freigegeben bzw. ist dort schon eingetragen — kein zusätzlicher Build-Aufwand |

---

## Complexity estimate

**Size:** M

| Signal | Value |
|--------|-------|
| v1 features | 6 |
| Backend needed | Yes |
| Auth needed | Yes |
| Third-party integrations | 0 |
| Real-time / sync | No |
| Agentic / AI | Yes |

**Rough build estimate:** Kein fester Zeitrahmen — Nutzer arbeitet Schritt für Schritt ohne Termindruck
**Complexity driver:** Nicht die Grundstruktur von Remote Hands (Datei-I/O + Exec-RPC ist simpel), sondern die saubere technische Integration auf Claude-Seite (entfernter Datei-/Befehlszugriff ununterscheidbar von lokal) und die Absicherung des Exec-Endpoints gegen Missbrauch.

---

## Agentic flag

**Contains AI agent logic:** Yes
**Agent type:** Single agent mit Remote-Tool-Zugriff — die eine zentrale Claude-Session auf dem PC trifft alle Entscheidungen und nutzt Remote Hands als Werkzeug für entfernte Datei-/Befehlsoperationen; auf den Knoten läuft kein eigener Agent.
**Hinweis:** `agent:` (Multi-Agent-Architektur) bewusst übersprungen — nach der Vereinfachung auf "eine Claude-Session + Remote-Tool" ist das kein Multi-Agenten-System, das eine eigene Agent-Architektur bräuchte.

---
## Architecture decisions
> Decided during architect: — 2026-12-12
> Full detail in ARCHITECTURE.md

- Project type: API service / System-Daemon (kein UI)
- RPC-Stil: gRPC statt REST/JSON — natives Streaming für Exec-Output und Datei-Chunks
- Schichtstruktur: `rpcserver` (Transport) → `guard` (Sicherheitsgrenzen) → `fileops`/`execrunner` (Kernlogik)
- Dateizugriff PC-seitig: FUSE-Mount über denselben Token+TLS-Kanal, keine zweite Sicherheitsstrecke
- Testing: Unit (guard/authn) + Integration (gRPC gegen echtes Temp-Verzeichnis) immer, E2E gegen echte VPS manuell
- Code-Qualität: `gofmt`/`goimports` + `golangci-lint` + `govulncheck`, Conventional Commits, Pre-Commit-Hook mit Test+Lint
