# RUNBOOK: neuen Knoten einrichten

Vollständig ausformulierte Befehlsfolge für einen neuen VPS/Server unter Remote
Hands. Ersetzt in jedem Befehl:

- `<NODE>` — frei wählbarer Kurzname, z.B. `abf24` (für Dateinamen lokal)
- `<HOST>` — Hostname des Servers, z.B. `abf24.net`
- `<IP>` — IPv4-Adresse des Servers, z.B. `185.185.82.56` (wird im Zertifikat
  als SAN gebraucht und in `projects.json` statt des Hostnamens verwendet,
  siehe Schritt 11 — vermeidet IPv6-Verbindungsfehler bei Hostnamen mit
  AAAA-Eintrag ohne lokale Route)
- `<PORT>` — Port des Daemons, z.B. `8443`
- `<SSH_USER>` — Login-User auf dem Server für `scp`/Administration

Schritte 1–8 führt der Nutzer selbst auf dem Server aus (SSH) — Claude Code
initiiert keine SSH-Logins (siehe BRIEF.md). Schritte 9–13 laufen lokal auf
dem PC.

**Konfig (einziger Weg, kein A/B — entspricht `abf24` und `vpsone`):**
`REMOTE_HANDS_ROOT=/`, Daemon läuft als `User=root`, kein
`ProtectSystem`/`ProtectHome`/`ReadWritePaths` in der systemd-Unit. Grund:
echte Projekte auf einem Knoten liegen an verschiedenen Systempfaden
(`/opt/*`, `/root/*`, `/home/*`, `/var/www/*`) statt unter einem gemeinsamen
Projekt-Root — ein fester, eingeschränkter Root hätte die meisten davon
unerreichbar gemacht. Das ist eine bewusste Entscheidung mit vollem
Root-Risiko für den Daemon, siehe `ARCHITECTURE.md` → „Security boundaries"
und Decisions-Log. Kein eigener Service-User, kein separates
Projekt-Wurzelverzeichnis nötig.

## Server-seitig

### 1. Benötigte Ordner anlegen
```bash
sudo mkdir -p /opt/remotehands
sudo mkdir -p /etc/remotehands
```

### 2. Binary bauen und kopieren (Kommandos links lokal, rechts auf dem Server)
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

### 3. TLS-Zertifikat erzeugen (self-signed, 10 Jahre gültig)
```bash
sudo openssl req -x509 -newkey rsa:4096 -nodes -days 3650 \
  -keyout /etc/remotehands/key.pem \
  -out /etc/remotehands/cert.pem \
  -subj "/CN=<HOST>" \
  -addext "subjectAltName=IP:<IP>"
sudo chmod 600 /etc/remotehands/key.pem
sudo chmod 644 /etc/remotehands/cert.pem
```

### 4. Token erzeugen
```bash
sudo bash -c 'openssl rand -hex 32 > /etc/remotehands/token.txt'
sudo chmod 600 /etc/remotehands/token.txt
cat /etc/remotehands/token.txt
```
Den angezeigten Hex-String (64 Zeichen, keine Leerzeichen/Zeilenumbrüche)
für Schritt 10 notieren.

### 5. `/etc/remotehands/remotehands.env` anlegen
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

### 6. systemd-Unit anlegen und starten
Kein `ProtectSystem`/`ProtectHome`/`ReadWritePaths` — die würden `/root`,
`/home` unsichtbar machen bzw. Schreiben außerhalb eines
`ReadWritePaths`-Verzeichnisses blockieren, trotz `REMOTE_HANDS_ROOT=/`:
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
sudo systemctl daemon-reload
sudo systemctl enable --now remotehands
sudo systemctl status remotehands
```

### 7. Firewall: Port nur für die eigene PC-IP freigeben
```bash
sudo ufw allow from <PC-IP> to any port <PORT> proto tcp
```

### 8. Eigene Registry anlegen
Innerhalb von `REMOTE_HANDS_ROOT` (also z.B. unter `/root/projects.json`)
eine Datei im selben Format wie `/home/franz/projects.json` anlegen — sie
listet die echten Projekte des Knotens, damit das Projektmenü sie
verschachtelt anzeigen kann (siehe Schritt 13). Beispiel-Eintrag:
```json
{
  "title": "Projekte",
  "projects": [
    {
      "name": "<Projektname>",
      "path": "<absoluter Pfad auf dem Server, z.B. /opt/beispiel>",
      "desc": "<Kurzbeschreibung>",
      "file": "<absoluter Pfad zur Startdatei, z.B. /opt/beispiel/CLAUDE.md>"
    }
  ]
}
```

## PC-seitig

### 9. Lokale Werkzeuge bauen (einmalig, falls noch nicht vorhanden)
```bash
cd ~/ai-cloud-daemon
go build -o ~/go/bin/remotehands-mount ./cmd/remotehands-mount
go build -o ~/go/bin/remotehands-cat ./cmd/remotehands-cat
go build -o ~/go/bin/remotehands-exec ./cmd/remotehands-exec
```
`~/go/bin` muss im `PATH` stehen (bei bestehendem Go-Setup normalerweise
schon der Fall — prüfen mit `which remotehands-cat`).

### 10. Zertifikat und Token lokal ablegen
```bash
mkdir -p ~/.remotehands
scp <SSH_USER>@<HOST>:/etc/remotehands/cert.pem ~/.remotehands/<NODE>-cert.pem
```
Token direkt aus Schritt 4 übernehmen (NUR der reine 64-stellige Hex-String,
keine Formatierungsreste wie führende Zeichen oder Zeilenumbrüche):
```bash
echo -n "<der-64-stellige-hex-token-aus-schritt-4>" > ~/.remotehands/<NODE>.token
chmod 600 ~/.remotehands/<NODE>.token
```

### 11. Verbindung testen, ohne Mount
```bash
remotehands-cat -addr <IP>:<PORT> -token "$(cat ~/.remotehands/<NODE>.token)" \
  -cacert ~/.remotehands/<NODE>-cert.pem -path <bekannter-pfad-relativ-zu-REMOTE_HANDS_ROOT>
```
Bei Verbindungsfehlern (`network is unreachable` o.ä.): `<HOST>` löst evtl.
eine IPv6-Adresse ohne lokale Route auf — immer die IPv4-Adresse `<IP>`
direkt verwenden, nie den Hostnamen.

### 12. Mountpoint anlegen (bleibt leer, bis ein Unterprojekt gemountet wird)
```bash
mkdir -p /home/franz/remote-<NODE>
```

### 13. In `/home/franz/projects.json` eintragen
Über `/menu` im Chat:
```
add-node <NODE> <IP>:<PORT> /home/franz/remote-<NODE> /home/franz/.remotehands/<NODE>.token /home/franz/.remotehands/<NODE>-cert.pem
```
`file` im resultierenden Eintrag auf die node-relative Registry aus Schritt 8
setzen (verschachteltes Menü, z.B. `root/projects.json`).

## Siehe auch

- `ARCHITECTURE.md` — Security-Boundaries, Decisions-Log (Begründung für
  `REMOTE_HANDS_ROOT=/` + `User=root`)
- `~/.claude/commands/menu.md` — Projektmenü-Logik, Mount-Lebenszyklus,
  `add-node`, Mount-Abgleich
- `deploy/node-mount.sh` — Mount/Unmount-Wrapper (`-subpath` für gezielten
  Mount eines Unterprojekts statt der ganzen Knoten-Wurzel)
- `cmd/remotehands-exec` — Befehle auf dem Knoten ausführen (z.B.
  `systemctl is-active <service>`), ohne Mount, analog zu `remotehands-cat`
