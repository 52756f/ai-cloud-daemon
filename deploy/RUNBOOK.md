# RUNBOOK: neuen Knoten einrichten

Vollständig ausformulierte Befehlsfolge für einen neuen VPS/Server unter Remote
Hands. Ersetzt in jedem Befehl:

- `<NODE>` — frei wählbarer Kurzname, z.B. `abf24` (für Dateinamen lokal)
- `<HOST>` — Hostname des Servers, z.B. `abf24.net`
- `<IP>` — IPv4-Adresse des Servers, z.B. `185.185.82.56` (wird im Zertifikat
  als SAN gebraucht und in `projects.json` statt des Hostnamens verwendet,
  siehe Schritt 13 — vermeidet IPv6-Verbindungsfehler bei Hostnamen mit
  AAAA-Eintrag ohne lokale Route)
- `<PORT>` — Port des Daemons, z.B. `8443`
- `<SSH_USER>` — Login-User auf dem Server für `scp`/Administration

Schritte 1–8 führt der Nutzer selbst auf dem Server aus (SSH) — Claude Code
initiiert keine SSH-Logins (siehe BRIEF.md). Schritte 9–15 laufen lokal auf
dem PC.

## Server-seitig

### 1. Benötigte Ordner anlegen
```bash
sudo mkdir -p /opt/remotehands
sudo mkdir -p /etc/remotehands
```

### 2. Service-User anlegen (Normalfall: eingeschränkter Zugriff)
```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin remotehands
```
**Nur wenn Variante B (voller Zugriff, siehe Schritt 7) gewählt wird, diesen
Schritt überspringen** — dort läuft der Dienst als `root`.

### 3. Projekt-Wurzelverzeichnis anlegen (nur Variante A, siehe Schritt 7)
```bash
sudo mkdir -p /srv/remotehands/project
sudo chown remotehands:remotehands /srv/remotehands/project
```
Bei Variante B (`REMOTE_HANDS_ROOT=/`) entfällt dieser Schritt — die Wurzel
ist das bestehende Dateisystem.

### 4. Binary bauen und kopieren (Kommandos links lokal, rechts auf dem Server)
Lokal:
```bash
cd ~/ai-cloud-daemon
GOOS=linux GOARCH=amd64 go build -o /tmp/remotehands-<NODE> ./cmd/remotehands
scp /tmp/remotehands-<NODE> <SSH_USER>@<HOST>:/tmp/remotehands
```
Auf dem Server:
```bash
sudo mv /tmp/remotehands /opt/remotehands/remotehands
sudo chown root:root /opt/remotehands/remotehands
sudo chmod 755 /opt/remotehands/remotehands
```

### 5. TLS-Zertifikat erzeugen (self-signed, 10 Jahre gültig)
```bash
sudo openssl req -x509 -newkey rsa:4096 -nodes -days 3650 \
  -keyout /etc/remotehands/key.pem \
  -out /etc/remotehands/cert.pem \
  -subj "/CN=<HOST>" \
  -addext "subjectAltName=IP:<IP>"
sudo chmod 600 /etc/remotehands/key.pem
sudo chmod 644 /etc/remotehands/cert.pem
```

### 6. Token erzeugen
```bash
sudo bash -c 'openssl rand -hex 32 > /etc/remotehands/token.txt'
sudo chmod 600 /etc/remotehands/token.txt
cat /etc/remotehands/token.txt
```
Den angezeigten Hex-String (64 Zeichen, keine Leerzeichen/Zeilenumbrüche)
für Schritt 10 notieren.

### 7. `/etc/remotehands/remotehands.env` anlegen

**Variante A — fester Projektordner (Standard, empfohlen):**
```bash
sudo tee /etc/remotehands/remotehands.env >/dev/null <<EOF
REMOTE_HANDS_ROOT=/srv/remotehands/project
REMOTE_HANDS_TOKEN=$(cat /etc/remotehands/token.txt)
REMOTE_HANDS_ADDR=:<PORT>
REMOTE_HANDS_CERT_FILE=/etc/remotehands/cert.pem
REMOTE_HANDS_KEY_FILE=/etc/remotehands/key.pem
EOF
sudo chmod 600 /etc/remotehands/remotehands.env
```

**Variante B — voller Zugriff auf verschiedene Systempfade** (mehrere
Projekte an verschiedenen Stellen wie `/opt/*`, `/root/*`, `/home/*`,
`/var/www/*` — wie bei abf24; siehe `ARCHITECTURE.md` → „Security
boundaries" für den Tradeoff):
```bash
sudo tee /etc/remotehands/remotehands.env >/dev/null <<EOF
REMOTE_HANDS_ROOT=/
REMOTE_HANDS_TOKEN=$(cat /etc/remotehands/token.txt)
REMOTE_HANDS_ADDR=:<PORT>
REMOTE_HANDS_CERT_FILE=/etc/remotehands/cert.pem
REMOTE_HANDS_KEY_FILE=/etc/remotehands/key.pem
EOF
sudo chmod 600 /etc/remotehands/remotehands.env
```

### 8. systemd-Unit anlegen und starten

**Variante A:**
```bash
sudo tee /etc/systemd/system/remotehands.service >/dev/null <<'EOF'
[Unit]
Description=Remote Hands - gRPC-Daemon fuer Datei-/Befehlszugriff
After=network.target

[Service]
ExecStart=/opt/remotehands/remotehands
EnvironmentFile=/etc/remotehands/remotehands.env
Restart=on-failure

User=remotehands
Group=remotehands

ProtectSystem=strict
ProtectHome=true
NoNewPrivileges=true
PrivateTmp=true
ReadWritePaths=/srv/remotehands

[Install]
WantedBy=multi-user.target
EOF
```

**Variante B** (kein `ProtectSystem`/`ProtectHome`/`ReadWritePaths` — die
würden `/root`, `/home` unsichtbar machen bzw. Schreiben außerhalb des
`ReadWritePaths`-Verzeichnisses blockieren, trotz `REMOTE_HANDS_ROOT=/`):
```bash
sudo tee /etc/systemd/system/remotehands.service >/dev/null <<'EOF'
[Unit]
Description=Remote Hands - gRPC-Daemon fuer Datei-/Befehlszugriff
After=network.target

[Service]
ExecStart=/opt/remotehands/remotehands
EnvironmentFile=/etc/remotehands/remotehands.env
Restart=on-failure

User=root
Group=root

NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF
```

Danach, für beide Varianten:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now remotehands
sudo systemctl status remotehands
```

### 9. Firewall: Port nur für die eigene PC-IP freigeben
```bash
sudo ufw allow from <PC-IP> to any port <PORT> proto tcp
```

### 10. Optional, bei mehreren Projekten auf dem Knoten: eigene Registry anlegen
Nur falls der Knoten mehrere Unterprojekte hat (Variante B). Innerhalb von
`REMOTE_HANDS_ROOT`, z.B. unter `/root/projects.json`, eine Datei im selben
Format wie `/home/franz/projects.json` anlegen — Beispiel-Eintrag:
```json
{
  "title": "Projekte",
  "projects": [
    {
      "name": "<Projektname>",
      "path": "<absoluter Pfad auf dem Server, z.B. /opt/beispiel>",
      "desc": "<Kurzbeschreibung>",
      "file": "<absoluter Pfad zur Startdatei, z.B. /opt/beispiel/PROJEKT.md>"
    }
  ]
}
```

## PC-seitig

### 11. Lokale Werkzeuge bauen (einmalig, falls noch nicht vorhanden)
```bash
cd ~/ai-cloud-daemon
go build -o ~/go/bin/remotehands-mount ./cmd/remotehands-mount
go build -o ~/go/bin/remotehands-cat ./cmd/remotehands-cat
```
`~/go/bin` muss im `PATH` stehen (bei bestehendem Go-Setup normalerweise
schon der Fall — prüfen mit `which remotehands-cat`).

### 12. Zertifikat und Token lokal ablegen
```bash
mkdir -p ~/.remotehands
scp <SSH_USER>@<HOST>:/etc/remotehands/cert.pem ~/.remotehands/<NODE>-cert.pem
```
Token direkt aus Schritt 6 übernehmen (NUR der reine 64-stellige Hex-String,
keine Formatierungsreste wie führende Zeichen oder Zeilenumbrüche):
```bash
echo -n "<der-64-stellige-hex-token-aus-schritt-6>" > ~/.remotehands/<NODE>.token
chmod 600 ~/.remotehands/<NODE>.token
```

### 13. Verbindung testen, ohne Mount
```bash
remotehands-cat -addr <IP>:<PORT> -token "$(cat ~/.remotehands/<NODE>.token)" \
  -cacert ~/.remotehands/<NODE>-cert.pem -path <bekannter-pfad-relativ-zu-REMOTE_HANDS_ROOT>
```
Bei Verbindungsfehlern (`network is unreachable` o.ä.): `<HOST>` löst evtl.
eine IPv6-Adresse ohne lokale Route auf — immer die IPv4-Adresse `<IP>`
direkt verwenden, nie den Hostnamen.

### 14. Mountpoint anlegen (bleibt leer, bis ein Unterprojekt gemountet wird)
```bash
mkdir -p /home/franz/remote-<NODE>
```

### 15. In `/home/franz/projects.json` eintragen
Über `/menu` im Chat:
```
add-node <NODE> <IP>:<PORT> /home/franz/remote-<NODE> /home/franz/.remotehands/<NODE>.token /home/franz/.remotehands/<NODE>-cert.pem
```
`file` im resultierenden Eintrag auf die node-relative Registry aus Schritt 10
setzen (verschachteltes Menü) — oder direkt auf eine `CLAUDE.md`/`PROJEKT.md`,
falls der Knoten nur ein einziges Projekt ohne eigene Registry hat (Variante A).

## Siehe auch

- `ARCHITECTURE.md` — Security-Boundaries, Decisions-Log (Begründung für
  Abweichungen pro Knoten)
- `~/.claude/commands/menu.md` — Projektmenü-Logik, Mount-Lebenszyklus,
  `add-node`, Mount-Abgleich
- `deploy/node-mount.sh` — Mount/Unmount-Wrapper (`-subpath` für gezielten
  Mount eines Unterprojekts statt der ganzen Knoten-Wurzel)
