# RUNBOOK: neuen Knoten einrichten

Checkliste für einen neuen VPS/Server unter Remote Hands. Server-seitige Schritte
(SSH, systemd, Firewall) führt der Nutzer selbst aus — Claude Code initiiert
keine SSH-Logins (siehe BRIEF.md).

## 1. Server-seitig

1. **Binary bauen und kopieren:**
   ```bash
   GOOS=linux GOARCH=amd64 go build -o remotehands ./cmd/remotehands
   scp remotehands <user>@<host>:/tmp/
   # auf dem Server:
   mv /tmp/remotehands /opt/remotehands/remotehands
   chown root:root /opt/remotehands/remotehands && chmod 755 /opt/remotehands/remotehands
   ```

2. **TLS-Zertifikat (self-signed) und Token erzeugen**, z.B. mit `openssl req` (CN = Hostname,
   SAN = IP-Adresse) und einem zufälligen Hex-String als Token. Beides unter `/etc/remotehands/`
   ablegen (z.B. `cert.pem`, `key.pem`, `token.txt`).

3. **`/etc/remotehands/remotehands.env` füllen:** Zertifikats-/Key-Pfade, Token-Pfad,
   `REMOTE_HANDS_ROOT`. Dabei entscheiden:
   - **Ein fester Projektordner** (z.B. `/srv/remotehands/project`), wenn der Knoten
     nur EIN Projekt verwaltet — Standardempfehlung, Root-Scoping bleibt wirksam.
   - **`REMOTE_HANDS_ROOT=/`**, wenn mehrere Projekte an verschiedenen Systempfaden
     liegen (wie `/opt/*`, `/root/*`, `/home/*`, `/var/www/*` bei abf24) — dann macht
     das Root-Scoping effektiv nichts mehr. Bewusste Entscheidung pro Knoten,
     siehe `ARCHITECTURE.md` → „Security boundaries" und Decisions-Log.

4. **systemd-Unit anlegen** (Vorlage: `deploy/remotehands.service` in diesem Repo):
   - Normalfall: `User=remotehands` (dedizierter Service-User), `ProtectSystem=strict`,
     `ProtectHome=true`, `ReadWritePaths=<REMOTE_HANDS_ROOT>`.
   - Bei `REMOTE_HANDS_ROOT=/` mit vollem Zugriff gewünscht: `User=root`, UND
     `ProtectSystem=strict`/`ProtectHome=true`/`ReadWritePaths=...` weglassen — sonst
     bleiben `/root`, `/home` unsichtbar bzw. alles außerhalb von `ReadWritePaths`
     schreibgeschützt, trotz `REMOTE_HANDS_ROOT=/`. Beide Einschränkungen (Prozessrechte
     UND Dateisystem-Sichtbarkeit) müssen zusammenpassen.
   ```bash
   systemctl daemon-reload
   systemctl enable --now remotehands
   systemctl status remotehands
   ```

5. **Firewall:** Port nur für die eigene PC-IP freigeben (`ufw allow from <PC-IP> to any port <port> proto tcp`).

6. **Optional, aber empfohlen bei mehreren Projekten auf dem Knoten:** eine eigene
   `projects.json` (gleiches Format wie `/home/franz/projects.json`) irgendwo unter
   `REMOTE_HANDS_ROOT` anlegen, die die Unterprojekte des Knotens mit ihren echten
   absoluten Pfaden auf dem Server listet (Vorbild: `root/projects.json` bei abf24).

## 2. PC-seitig

7. **Zertifikat + Token lokal ablegen:**
   ```bash
   mkdir -p ~/.remotehands
   # cert.pem vom Server kopieren nach ~/.remotehands/<name>-cert.pem
   # Token (NUR der reine Hex-String, keine Formatierungsreste wie Zeilenumbrueche
   # oder vorangestellte Zeichen) nach ~/.remotehands/<name>.token
   ```

8. **Verbindung testen**, ohne Mount:
   ```bash
   remotehands-cat -addr <host>:<port> -token "$(cat ~/.remotehands/<name>.token)" \
     -cacert ~/.remotehands/<name>-cert.pem -path <bekannter-pfad>
   ```
   Bei Verbindungsfehlern auf IPv6/DNS-Fallstricke achten: löst der Hostname eine
   IPv6-Adresse ohne lokale Route auf, direkt die IPv4-Adresse verwenden (`<ip>:<port>`
   statt `<hostname>:<port>`) — dauerhaft auch so in `projects.json` eintragen.

9. **In `/home/franz/projects.json` eintragen** über `/menu`:
   ```
   add-node <name> <addr> <mountpoint> <token_file> [cacert]
   ```
   `mountpoint` als leeres Verzeichnis, bleibt leer, bis ein Unterprojekt gemountet
   wird. `file` zeigt auf die node-relative `projects.json` aus Schritt 6 (verschachteltes
   Menü) — oder direkt auf eine `CLAUDE.md`/`PROJEKT.md`, falls der Knoten nur ein
   einziges Projekt ohne eigene Registry hat.

## Siehe auch

- `ARCHITECTURE.md` — Security-Boundaries, Decisions-Log (Begründung für Abweichungen
  pro Knoten)
- `~/.claude/commands/menu.md` — Projektmenü-Logik, Mount-Lebenszyklus, `add-node`
- `deploy/node-mount.sh` — Mount/Unmount-Wrapper (`-subpath` für gezielten Mount
  eines Unterprojekts statt der ganzen Knoten-Wurzel)
