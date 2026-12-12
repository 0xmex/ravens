# Änderungen

Alle nennenswerten Änderungen an Ravens stehen hier.
Das Format folgt [Keep a Changelog](https://keepachangelog.com/de/1.1.0/).
Versionen: `<Reforger-Major>.<Reforger-Minor>.<Release>` ab der ersten öffentlichen Version (1.9.0), der
Release-Zähler beginnt mit jeder Reforger-Version bei 0; `0.x.y` während der Entwicklung.
Huginn (Mod) und Muninn (Analyse-Programm) haben seit dem 8. Dezember 2026 eigene Versionen: Ein Abschnitt
`[Muninn x.y.z]` oder `[Huginn x.y.z]` gehört zum Release dieses Teils. Jedes Muninn liest jedes Huginn mit demselben
Zeilenformat (`HGN 1`). Bis 0.11.20 hatten beide eine gemeinsame Nummer (Abschnitte `[x.y.z]`).
Englische Fassung: [CHANGELOG.md](CHANGELOG.md).

## [Unveröffentlicht]

## [Muninn 0.11.27] - 2026-12-12 (Spieler-Anleitung)

### Neu
- Die Webseite hat die Anleitung für Spieler, auf Englisch und Deutsch (players.html, players.de.html, aus
  docs/PLAYER.md): warum Admins fragen, was das Spiel sendet, was es kostet, wie anonym es ist, und jede
  Spielerzeile im Log, mit einem Beispieldiagramm in Hell und Dunkel.

### Geändert
- Diagramme: hellere Auswirkungsfarben im Dark Mode, damit "slight" und "clear" auf dunklem Grund unterscheidbar bleiben.

## [Huginn 1.9.1] - 2026-12-12 (Auswirkungsfelder)

### Neu
- Die Minutenzeile bekommt `t33=`, `t50=` und `t100=` (Millisekunden in Frames ab 33, 50 und 100 ms),
  `world=` (Spielzeit gegen die Echtzeit: ein Frame über 100 ms bringt die Welt nur 100 ms weiter) und `ai=` (aktive KI).

## [Muninn 0.11.26] - 2026-12-12 (Auswirkung auf Spieler)

### Neu
- Diagramme: Server-FPS, Frame-Zeit und Client-FPS zeigen die Auswirkung auf die Spieler als Hintergrund, in vier
  Stufen von "players notice nothing" bis "game slows down" (schraffiert), jedes Diagramm mit eigener Legende;
  die Frame-Zeit hat gestrichelte Linien bei 33, 50 und 100 ms. Mit Huginn 1.9.1 je Minute, sonst aus `-logStats`
  geschätzt.
- Diagramme: Die Farben dieses Hintergrunds sind einstellbar, Rot bis Grün oder farbenblind-sicher (ein Farbton); die
  Seite merkt sich die Wahl, `muninn -chart -colors rg|cb` setzt sie für chart.html.
- Diagramme: Der Tooltip nennt Auswirkung, Spielgeschwindigkeit, FPS, längsten Frame und aktive KI der Minute.
- Diagramme: Jeder meldende Spieler bekommt eine eigene Linie (vorher sieben, der Rest teilte sich eine); das
  Client-FPS-Diagramm schaltet Plattformen an und aus und zeigt auf Wunsch eine Median-Linie je Plattform.
- Befunde `game_slowed` (wie lange das Spiel langsamer als Echtzeit lief, die niedrigste Spielgeschwindigkeit) und
  `player_impact` (wie lange Spieler den Server wahrscheinlich merkten), jeweils mit den FPS gegen `-maxFPS` in der
  schlechtesten Minute.
- Das Log eines Spiel-Clients wird erkannt (`-client` in der Befehlszeile): Muninn sagt das (`client_log`) und lässt
  die Befunde für Server weg, etwa fehlendes `-maxFPS`, `-logStats` oder Huginn.

### Geändert
- `muninn initcost -read <Ordner>` braucht nichts weiter: Die Ordner der Starts verraten die Mods und die Art der
  Messung (`-alone`, `-whole`, `-limits`). `-only <GUID>,…` reicht nur diese der gemessenen Mods ein.

## [Muninn 0.11.25] - 2026-12-09 (vier Läufe am Tag)

### Geändert
- Messanfragen: `ci/rules.json` in ravens-data kennt `runs_per_day` (Läufe in gleichen Abständen ab `run_at`), damit
  die Warteschlange mehrmals am Tag gemessen wird; der erwartete Lauf in der Antwort richtet sich danach.
- Messanfragen: Der erwartete Lauf in der Antwort verlinkt auf timeanddate.com, das ihn in der Zeitzone des Lesers
  zeigt (GitHub hat dafür kein Markup).

## [Muninn 0.11.24] - 2026-12-09 (Anfragen messen nach)

### Behoben
- Messanfragen messen einen `recheck`-Eintrag neu, statt ihn als schon gemessen zu beantworten.

## [Muninn 0.11.23] - 2026-12-09 (Nachmessen, ruhigerer Start)

### Geändert
- Community-Daten: Eine Mod, die zwei oder mehr andere braucht und nur vor Muninn 0.11.12 gemessen wurde (das die
  Ladereihenfolge der benötigten Mods festgelegt hat), steht im Index als `recheck`; Anfragen, der tägliche Lauf und
  `initcost -skip-known` messen sie neu. Eine Messung ab 0.11.12 ersetzt die älteren dieses Eintrags, statt ihn auf
  `differs` zu setzen (sie bleiben in der Historie).
- Meldungen: `Wrong GUID/name ... .st" in property "StringTableSource"` steht nicht mehr unter den Fehlern. Eine
  gepackte Mod enthält nur ihre Laufzeit-String-Tabellen, darum meldet die Engine das bei jedem Start für jede Mod
  mit eigenen Texten (37 auf einem Live-Server mit 145 Mods, Huginn darunter); die Texte funktionieren.

## [Muninn 0.11.22] - 2026-12-09 (eigener Server, messen, Sicherheit)

### Hinzugefügt
- Webseite: ein **Community data**-Link auf https://ravens-arma.github.io/ravens-data/ (und die Datenseite verlinkt
  zurück auf die Muninn-Seite).
- muninn-web und muninn-measure gehärtet: Sicherheits-Header mit Content-Security-Policy, HSTS über HTTPS,
  Server-Timeouts und Größengrenzen für Anfragen; der `/measure/`-Proxy leitet nur die vier Pfade des Add-ons weiter
  und behandelt dessen Antworten als eingesperrtes JSON; muninn-web liefert aus einer ungeprüften Kopie nur die
  Datendateien (JSON), nie Seiten oder Skripte, und begrenzt die Größe einer Kopie. muninn-measure hält den
  Auth-Token aus der Umgebung heraus, in der der ungeprüfte Workshop-Mod-Code läuft, verlangt an jedem Endpunkt
  einen Token von mindestens 16 Zeichen, startet steamcmd aus dem Volume, damit das Root-Dateisystem schreibgeschützt
  sein kann, und räumt alte Läufe auf. Die Compose-Dateien starten beide Container schreibgeschützt, entziehen alle
  Linux-Capabilities, verbieten neue Privilegien und begrenzen Prozesse und Speicher; das README ergänzt eine
  Egress-Firewall für den Mess-Container.
- `muninn data withdraw -mod <GUID>` zieht die Messungen einer Mod aus einem Issue zurück und lässt die übrigen
  Mods des Issues stehen; in ravens-data als `/withdraw <GUID> <Grund>`.
- Webseite: Die `config.json` eines Servers öffnet **Measure modset** (gelesen wird nur die Mod-Liste, im
  Browser): ein Knopf öffnet eine ausgefüllte Messanfrage in ravens-data, der `muninn initcost`-Befehl lässt sich
  kopieren, und „Measure on this server“ wartet auf das Add-on `muninn-measure`. Der Script-Budget-Tab fragt die
  Versionen, die den Community-Daten fehlen, genauso an.
- Messanfragen (Community-Daten): `muninn data request` beantwortet ein Issue mit einer Mod-Liste (GUID und
  Version; der Schlüssel ist beides, so wird die Version einer Unit gemessen, auch wenn andere bekannt sind) mit
  einer Zeile pro Mod: schon gemessen, wartet schon, aufgenommen mit dem erwarteten Lauf, oder nicht aufgenommen,
  wenn die Warteschlange voll ist. Die Läufe werden nach Mod-Anzahl und Download-Größe gepackt, nach den Regeln in
  `ci/rules.json` von ravens-data; `muninn data watch -queue` plant die in einem Lauf fälligen Anfragen als Gruppen
  mit festen Versionen.
- `muninn initcost -mods GUID@version` misst diese Version statt der neuesten.
- `muninn-web`, ein Docker-Image (`ghcr.io/ravens-arma/muninn-web`) mit Muninns Seite und einer Kopie der
  Community-Daten für den eigenen Server: beim Start und alle 6 Stunden von GitHub geholt, nur geänderte Dateien,
  jede gegen GitHubs Hash geprüft; im Volume gehalten für GitHub-Ausfälle; jede Instanz kann Spiegel einer anderen
  sein (nur genutzt, wenn GitHub nicht erreichbar ist, auf der Seite als nicht geprüft angezeigt). HTTPS optional mit
  Zertifikatsdateien, die bei Erneuerung neu geladen werden. Vom Muninn-Release gebaut und signiert. Einrichtung:
  `docker/muninn-web/README.md`.
- Webseite: Hinter `muninn-web` sagt der Script-Budget-Tab, woher die Community-Daten stammen (Commit und Datum), und
  warnt, wenn es die Kopie eines Spiegels ist oder sie seit mehr als 7 Tagen nicht abgeholt wurde.
- Images bleiben aktuell: Eine tägliche Prüfung baut muninn-web und muninn-measure der neuesten Release neu, wenn
  Debian ein Update für ein enthaltenes Paket hat oder Trivy eine behebbare Lücke findet (neuer Tag
  `:<version>-<datum>`, mit SBOM); neue Basis-Image-Digests von Dependabot werden übernommen und neu gebaut, sobald
  beide Images bauen. muninn-measure erscheint jetzt mit jeder Release. Releases, Seite und Images werden mit dem
  neuesten Go gebaut (0.11.21 war mit Go 1.24 gebaut, das keine Sicherheitsupdates mehr bekommt); govulncheck läuft
  bei jeder Änderung. Die GitHub Actions sind auf Commits festgelegt.
- `SECURITY.md`: wie man eine Lücke vertraulich meldet, was jeder Teil erreicht, und die Prüfung der Container.

## [Huginn 1.9.0] - 2026-12-08 (erste öffentliche Version)

Huginn im Workshop für alle: „Huginn - Ravens Server Monitor“ (6B0B5C75E278A8F2), für Reforger 1.9. Getestet auf
einem Live-Server mit Spielern auf PC und PlayStation 5.

### Geändert
- Die Server-Zeile nimmt den Namen aus dem neuen Schlüssel `serverName` in `huginn.json` und wird beim Start
  geschrieben. Der dedizierte Server kann seinen eigenen Namen nicht aus dem Spiel lesen (auf einem Live-Server kam
  keine Zeile); vorhandene Dateien bekommen den Schlüssel leer dazu.

## [Muninn 0.11.21] - 2026-12-08 (eigene Versionen)

### Geändert
- Huginn und Muninn haben eigene Versionen und Releases (Tags `muninn-v…` und `huginn-v…`): Ein Muninn-Release
  braucht kein Workshop-Update von Huginn, und Huginn bekommt nur dann eine neue Version, wenn sich die Mod ändert.
  Muninn liest jedes Huginn mit Zeilenformat 1.

## [0.11.20] - 2026-12-08 (umgezogen zu ravens-arma)

### Geändert
- Ravens ist in die GitHub-Organisation `ravens-arma` umgezogen: Das Repository ist https://github.com/ravens-arma/ravens,
  die Webseite https://ravens-arma.github.io/ravens/. Alte GitHub-Links leiten weiter, die alte Seitenadresse ebenso.
  Die Community-Daten sind mit umgezogen (`ravens-arma/ravens-data`).

## [0.11.19] - 2026-12-08 (Vertrauenskasten oben)

### Geändert
- Webseite: Der grüne Kasten „Your logs never leave your browser“ mit „Don't trust us: check it yourself“ steht jetzt
  oben über den Funktionskacheln. Die Prüfung bietet einen Weg ganz ohne Werkzeuge (in der neuesten Attestation auf
  GitHub nach dem SHA-256 suchen, den die Seite anzeigt) und die GitHub-CLI-Befehle für Windows, macOS und Linux.

## [0.11.18] - 2026-12-08 (selbst prüfen)

### Hinzugefügt
- Webseite: ein Kasten „Don't trust us: check it yourself“ unter der Dateiauswahl: der Offline-Test, was der
  Netzwerk-Tab des Browsers zeigt und wie man prüft, dass die Seite der Code auf GitHub ist.
- Release: GitHub signiert für jede Release-Datei und jede Datei der Webseite einen Build-Nachweis (Provenance);
  prüfen mit `gh attestation verify <datei> --repo ravens-arma/ravens`. Release-Notes und Admin-Guide erklären es.

## [0.11.17] - 2026-12-07 (Server-FPS richtig gelesen)

### Hinzugefügt
- Befunde `max_fps_missing` (Warnung: der Server läuft ohne `-maxFPS`) und `max_fps_above_recommended` (Hinweis:
  `-maxFPS` über Bohemias empfohlenen 60 bis 120; FPS darüber sind Reserve, ein Abfall vom Cap ist für sich kein
  Problem).
- Admin-Anleitung und KI-Anleitung: Abschnitt „Server FPS and frame time“, warum für Spieler die längsten Frames
  zählen und nicht die mittleren FPS, mit Bohemias Empfehlung und Meldungen aus dem Tracker.

### Geändert
- `mod_over_budget` setzt die Meldungen ins Verhältnis zur Sitzung: unter einer pro Stunde ist es ein Hinweis
  („rare, negligible“), ab einer pro Stunde eine Warnung mit der Rate. Der Ratschlag schlägt keine Einstellungen mehr
  vor, die die Mod vielleicht gar nicht hat.
- findings.json: `about` erklärt einer KI, wie Server-FPS zu lesen sind und dass Befunde nach ihrer Häufigkeit zu
  gewichten sind; `package` in `modset` heißt `not_in_folder` statt `missing` und steht in `about.terms`: nur der
  Mod-Ordner, den Muninn bekam, hatte das Paket nicht, der Server hatte die Mod. Eine KI hatte „missing“ als
  „diese Mods installieren“ gelesen.

## [0.11.16] - 2026-12-07 (richtige Mods in den Berichten für Mod-Autoren)

Version 0.11.15 wurde getaggt, aber nie veröffentlicht (GitHubs Release-Lauf startete nicht); 0.11.16 enthält ihre Änderungen.

### Behoben
- Die Berichte für Mod-Autoren gaben einer falschen Mod die Schuld an einer fehlenden Datei, wenn das anfordernde
  Prefab von mehreren Mods geändert wird (Smokeable Smokes für Ratnik-Ausrüstung aus `Character_USSR_BaseLoadout.et`,
  das 4 Mods ändern): solche Dateien werden keiner davon mehr zugeordnet; report.txt nennt alle, „the reference is in
  one of them“. Ein anforderndes Prefab trägt nur bei fehlenden Dateien die Schuld, nicht bei Fehlern im Inhalt einer
  Spieldatei.
- Zahlen in Ressourcenpfaden wurden in Meldungstexten durch N ersetzt (`Helmet_6B47_Close.et` als
  `Helmet_NBN_Close.et`), wodurch auch verschiedene Dateien in einer Meldungsgruppe landeten. Sie bleiben jetzt.
- Text in Anführungszeichen ohne Buchstaben bleibt in den bereinigten Texten erhalten (`Unknown keyword/data '<<'`,
  Merge-Konfliktmarker in einem Prefab, stand als `'…'` da).

## [0.11.14] - 2026-12-07 (Berichte für Mod-Autoren, Reiter Dependencies, geteilte Mod-Pakete)

### Behoben
- Mods, die auf mehrere Archive verteilt sind (`data.pak`, `data001.pak`, ...; BundeswehrMod und 9 weitere in einem
  Modset mit 149 Mods), wurden nur aus `data.pak` gelesen; Dateien der anderen Archive galten als „shipped by no mod
  of the modset“. Muninn liest jetzt alle (`-addons`, der Mod-Ordner der Seite, initcost).

### Hinzugefügt
- Muninns Seite: der Reiter „Dependencies“ zeigt das Modset als Graph (ein Pfeil von jeder Mod zu den Mods, die sie
  braucht, größere Punkte für Mods, die viele andere brauchen, Farben für Mods mit Fehlern). Zoomen mit Mausrad oder
  Knöpfen, Verschieben durch Ziehen des Hintergrunds, eine Mod ziehen heftet sie fest (Doppelklick löst sie), Suche
  nach Namen, Spiel-Addons auf Wunsch. Braucht den Mod-Ordner.
- Berichte für Mod-Autoren: je Mod die Exceptions und Fehler der Sitzung mit einer Vorlage zum Kopieren und einem
  Status: erst updaten (neuere Workshop-Version, mit `muninn -workshop`), erst prüfen (Mod nur erschlossen) oder
  meldbar. In `mod-reports.md`, report.txt (FOR MOD AUTHORS), findings.json (`mod_reports`) und dem neuen Reiter
  „Mod authors“ der Seite. Muninn verschickt nichts; die Checkliste bittet, zuerst nach früheren Meldungen zu suchen
  (Workshop-Seite, Discord oder GitHub der Mod, Arma-Discord #enf_showcases).
- Eine Datei, die in keiner Mod steckt (fehlt oder falscher Pfad), wird der Mod zugeordnet, deren Prefab oder Config
  sie anfordert, also dem zuletzt davor geladenen: report.txt nennt „named by <Prefab> of <Mod>“, findings.json
  `named_by` und `named_by_in`, die Meldungsgruppe die Mod mit `via: referrer` (7. Dezember 2026: ArsArmaBelt.xob,
  angefordert von einem Gürtel-Prefab aus RussianArmedForces-Core).

## [0.11.13] - 2026-12-07 (Verbindungsabbrüche mit Ursachen, ausblendbare Linien, höhere Diagramme)

### Hinzugefügt
- Verbindungsabbrüche: Muninn liest die RPL-Zeilen der Engine und führt jede beendete Spielerverbindung als
  Timeout, Verlassen oder Beenden durch den Server (Kick, Bann, Fehler, mit den Codes der Engine), jeweils mit Round
  Trip und Paketverlust der Verbindung in den 3 Minuten davor und ob die meisten Spieler gleichzeitig laggten
  (report.txt NETWORK, `disconnects` in findings.json mit jedem Abbruch, Befunde `disconnect_timeouts_widespread`,
  `disconnect_timeouts_own`, `disconnect_timeouts`, `disconnects_by_server`; Ereignisse in Charts). Die Identity in
  diesen Zeilen ist der Verbindungsindex C<n> aus `-logStats` (an einem Live-Log geprüft: 53 von 55 Abbrüchen).
- Charts: Jede Linie lässt sich per Klick auf ihren Namen aus- und einblenden (bei vielen Linien auch alle auf
  einmal), und die Diagrammhöhe wird über den Diagrammen gewählt (klein, mittel, groß; mittel ist der neue Standard,
  höher als bisher).
- Muninns Seite, Reiter Script budget: Der Schätzungshinweis nennt die Mods des Modsets, die nicht in den
  Community-Daten stehen; ihr Platz fehlt in der Summe, der echte freie Platz ist also kleiner als angezeigt.

## [0.11.12] - 2026-12-07 (Community-Daten: feste Ladereihenfolge, Spielversion einer Mod; Hinweis zur Budget-Schätzung)

### Hinzugefügt
- `muninn data built-for`: trägt aus dem Workshop nach, für welche Spielversion jede gemessene Mod-Version
  veröffentlicht wurde (`built_for` in den Community-Daten; die Workshop-Seite nennt die letzten 10 Versionen, ältere
  erhalten „unknown“). Der Ablage-Workflow ruft es nach `data add` auf; die Seite der Community-Daten markiert eine
  Mod-Version, die für ein älteres Spiel gebaut wurde als das, auf dem sie gemessen wurde.
- Muninns Seite, Reiter Script budget: ein Hinweis über den Balken, dass sie ohne Messung des ganzen Modsets eine
  Schätzung sind, der Server sehr wahrscheinlich weniger Platz braucht (gemeinsamer Code zählt dort einmal) und wie
  man den exakten Wert erhält (`initcost.json` von `muninn initcost -whole -limits`, zusammen mit dem Log gewählt).

### Behoben
- `muninn initcost -alone` lädt jedes Modset in einer festen Reihenfolge (jede Mod nach den Mods, die sie braucht,
  sonst nach GUID). Die Reihenfolge verschiebt die Werte leicht (RHS mit WCS_Armaments: 2 K statischer Speicher und
  1 Funktion/Typ), und die Reihenfolge einer `-mods`-Liste wechselt von Lauf zu Lauf; so „wich“ dieselbe Mod in den
  Community-Daten „ab“ (Bundeswehr Equipment - Stable 3.0.0, #11 gegen #15 und #18).

## [0.11.11] - 2026-12-07 (Community-Daten: benötigte Mods bei -mods, Mod-Listen einmal gemessen)

### Hinzugefügt
- `muninn initcost -no-lists`: misst eine Mod-Liste als eine Mod, statt ihre Mods einzeln zu messen. Der
  Mess-Workflow der Community-Daten nutzt das: Sein Plan gibt jede Mod genau einer Gruppe, und das Auflösen der
  Listen hat dieselben Mods (RHS, WCS_Armaments) in mehreren Gruppen eines Laufs gemessen.

### Behoben
- `muninn initcost -alone` mit `-mods` (der Mess-Workflow der Community-Daten) hielt eine Mod, deren benötigte Mods
  nicht in der Liste standen, für abhängigkeitslos: Der Server lud sie trotzdem, ihr Wert enthielt deren Kosten,
  „needs“ war leer und der eigene Anteil gleich dem Wert. Die benötigten Mods kommen jetzt aus den Paketen zum
  Modset dazu (einzeln gemessen nur, wenn sie in der Liste stehen). Betroffen waren 34 Community-Einträge, z. B.
  Silence PVE - Kunar: eigener Anteil 104, tatsächlich 9.

## [0.11.10] - 2026-12-07 (Netzwerk: Paketverlust und Round Trip je Spieler, Empfehlung je Befund, initcost -local)

### Hinzugefügt
- `muninn initcost -local <Projektordner>`: schätzt die Startkosten einer Mod in Arbeit aus ihrem entpackten
  Workbench-Projekt, mit den Workshop-Mods, die sie braucht, gegen einen Start ohne Mods (Skriptdateien, Klassen,
  statischer Speicher, Anteil an den Skript-Limits, eigener Anteil). Gibt das Ergebnis nur aus, als Schätzung
  gekennzeichnet; nichts wird gespeichert oder eingereicht. Gegen ein beidseitig gemessenes Workshop-Paket geprüft:
  gleiche Werte.
- Netzwerk: Paketverlust und Round-Trip-Zeit jedes verbundenen Clients aus den `-logStats`-Zeilen (bisher gelesen,
  aber nirgends gezeigt). Bericht (SERVER PERFORMANCE, network) und findings.json (`network`) sagen, ob Clients
  gemeinsam Pakete verloren (gemeinsame Ursache: Netz des Hosters oder ein Server-Hänger) oder jeder für sich
  (seine Leitung); Befunde `packet_loss_widespread` und `packet_loss_clients`. Lag-Spitzen, die viele Spieler
  gleichzeitig haben (Round Trip mindestens doppelt so hoch wie der eigene Median und 100 ms mehr), werden gezählt
  und mit Server-Hängern im selben Intervall abgeglichen: Befund `lag_spikes_widespread`. Was PktLoss und Rtt
  bedeuten, ist auf einem Testserver kalibriert (tools/netcal.sh, docs/DESIGN.md): PktLoss ist der Anteil der
  Pakete vom Server zum Client, die verloren gingen oder zu spät kamen, Rtt die volle Umlaufzeit, die ein
  Server-Hänger nicht erhöht. Charts zeigt **Packet loss**, **Round trip time** mit einer Linie
  je Verbindung und **Clients affected at once**.
- Huginn misst auf dem Server jede Sekunde die Verbindung jedes Spielers (`net`-Zeilen je Spieler und Minute,
  `netwide`-Zeilen für Sekunden, in denen die meisten Spieler gleichzeitig laggen oder Pakete verlieren;
  `huginn.json`-Schlüssel `net`); die Spieler senden dafür nichts. Die freiwillige Client-Messung meldet zusätzlich
  Ping und Paketverlust auf dem Weg des Spielers zum Server, den der Server selbst nicht sieht (der Optionstext sagt
  das in 13 Sprachen). Muninn zeigt das je Spieler mit Pseudonym und Plattform, gleicht gemeinsame Sekunden mit
  Huginns Hänger-Zeiten ab und nimmt seine Netzwerk-Befunde daraus (`net_widespread`, `net_players`,
  `net_upload_loss`); Charts markiert die gemeinsamen Sekunden.
- Empfehlungen: Jeder Befund hat Muninns ersten Schritt (`advice` in findings.json), und report.txt beginnt mit
  **WHAT TO DO**: die Befunde, Probleme zuerst, jeweils mit ihrem Schritt. Eine KI, die findings.json liest, nimmt
  ihn als Ausgangspunkt (docs/AI.md).

### Behoben
- Client-Messung: Die Entscheidung des Spielers, Leistungsdaten zu senden, ging jedes Mal verloren, wenn das Spiel
  einen Server mit Mods verließ (im Vanilla-Hauptmenü verwirft das Spiel unbekannte Einstellungen); Spieler mussten
  sie bei jedem Besuch neu einschalten. Huginn hält sie jetzt zusätzlich in `huginn_client.json` im Profil des
  Spielers und stellt sie wieder her, sobald eine Welt mit Huginn lädt.
- Community-Daten: Die Zusammenfassung einer Messung führt die von Muninn ausgelassenen Mods mit Grund auf, zeigt
  Mods ohne Skripte als „no scripts“ statt mit Nullen und nennt neben dem Wert mit den benötigten Mods den eigenen
  Anteil der Mod. Fehlt das Paket einer Mod, nennt der Grund jetzt den gescheiterten vollen Start als Ursache.
- Community-Daten: `muninn data watch` lässt Mods aus, die eine Mod brauchen, die nicht mehr im Workshop ist (ihre
  Seite fehlt, die Seiten der abhängigen Mods führen sie aber noch). Der Server kann sie nicht herunterladen, die
  Messung scheiterte also jedes Mal; der Plan führt sie unter „left out“, und sie kommen zurück, sobald ihr Autor
  das behebt.

## [0.11.9] - 2026-12-07 (Modset als Ganzes gemessen, Static-Initializer-Fix, entfernte Workshop-Mods)

### Hinzugefügt
- `muninn initcost -whole`: startet nur das Spiel ohne Mods und das ganze Modset (kein Start je Mod); mit `-limits`
  misst es den genauen Platz, den das Modset unter beiden Script-Limits lässt. initcost.json nennt jetzt das
  gemessene Modset (`modset`: GUID, Name, Version; `mode: "whole"`).
- Script budget auf der Seite: Wählt man eine `initcost.json` des ganzen Modsets zusammen mit dem Log, zeigt der Tab
  den gemessenen freien Platz statt der Summe der Community-Anteile (die bei großen Modsets zu hoch ist). Die
  Modsets werden über die GUIDs abgeglichen: gleiches Modset ist gemessen, ein paar Mods mehr oder weniger werden
  geschätzt und genannt, eine andere Spiel- oder Mod-Version verlangt eine neue Messung. Der Tab erklärt, warum und
  wie; ebenso die Admin-Anleitung (neuer Abschnitt „The script budget on Muninn's page“). Die Messung bleibt lokal,
  sie gehört nicht zu den Community-Daten.
- Script budget: aufaddierte Werte sind mit ≈ markiert, und die Hinweise sagen, bei welchem Limit die Summe zu
  hoch liegt (Functions und generische Typen); der Tab warnt, wenn von einem Limit weniger als 2 % frei sind.

### Behoben
- `initcost -limits`: War das Functions/Types-Limit fast voll, lief die Suche nach den Static Initializers in dieses
  Limit (jedes `static ref`-Objekt belegt dort auch Platz) und zeigte viel zu wenig Platz (ein Server mit 146 Mods:
  22 frei statt 333). Muninn unterscheidet jetzt die beiden Fehler (der Absturz in `#InitGlobals` steht in
  `crash.log`) und misst die Static Initializers dann mit einfachen `static int`-Proben erneut, umgerechnet in die
  übliche Einheit (initcost.json `statics_int`, `vanilla_statics_int`; `statics_blocked`, wenn auch das scheitert).
  Die Community-Werte behalten ihre Einheit.
- `initcost`: Scheitert der erste Start, weil eine Mod oder eine, die sie braucht, nicht mehr im Workshop ist
  („Addon ... was not found on workshop“, z. B. CIE Marder 1A3, das mehrere Bundeswehr-Mods brauchen), lässt Muninn
  diese Mods weg (im Workshop nachgeschlagen), sagt warum und startet neu; die weggelassenen Mods stehen als nicht
  gemessen in der Messung. Und mit `-alone` wird eine Mod, deren Paket (oder das einer Mod, die sie braucht) fehlt,
  nicht mehr gemessen: allein brächte sie ihre Abhängigkeiten unbemerkt mit, und ihr Wert enthielte deren. Beides
  ist im Mess-Workflow am 7. Dezember 2026 passiert (fünf Gruppen mit Werten samt Abhängigkeiten, abgelehnt).
- Seite: Eine `initcost.json`, die nach einem Log gewählt wird, kommt zu den offenen Sitzungen dazu, statt sie zu
  ersetzen (und ein Log nach einer `initcost.json` behält diese), so lassen sich Log und Messung nacheinander wählen.
  Eine `initcost.json` von `-whole` allein zeigt das gemessene Modset und sagt, dass sie zum Log gehört.

## [0.11.8] - 2026-12-07 (offizielle Addons, jede .gproj)

### Hinzugefügt
- Offizielle Addons: Die eigenen Addons des Spiels (core, data und DLCs wie Rally) werden an ihrem Pfad im
  `./addons`-Ordner des Servers erkannt. Der Bericht nennt sie getrennt („146 mods, game and DLC core, data, rally“),
  findings.json markiert sie mit `"official": true`, `initcost` misst sie nicht (das Spiel lädt sie bei jedem Start,
  auch ohne Mods, sie stecken also im Start ohne Mods; ein Start würde sie im Workshop suchen) und das Script-Budget
  lässt sie weg.
- Script budget: Auf einem Server, der gestartet ist, wird eine Summe der eigenen Anteile über einem Limit als
  Überschätzung erklärt (Mods mit gemeinsamen generischen Typen zählen diese jeweils mit), statt als Überschreitung.

### Behoben
- Mod-Pakete, deren Projektdatei nicht `addon.gproj` heißt (ACE-Dev-Builds: `dev.gproj`, `BetterViewDistance.gproj`,
  ...), wurden nicht gefunden: Namen, Versionen und Abhängigkeiten fehlten im Bericht, in `initcost` und auf der
  Seite, und so eine Messung ließ sich nicht einreichen. Muninn nimmt jetzt jede `<Name>.gproj`.

## [0.11.7] - 2026-12-07 (Script-Budget erklärt)

### Geändert
- Script budget: Jedes Limit nennt den Fehler, den ein Server darüber loggt, und ein Link führt zur Erklärung im
  Admin-Leitfaden. Der Absturz in `#InitGlobals` gehört zu Functions/Types, nicht zu den Static Initializers, wie
  die erste Fassung schrieb.

### Behoben
- Script budget: Die eigenen Addons des Spiels (core, data) zählen nicht mehr als ungemessene Mods; ihre Scripts
  stecken schon im Platz, den das Spiel lässt.

## [0.11.6] - 2026-12-07 (Script-Budget)

### Hinzugefügt
- Muninn-Seite: Reiter **Script budget** für eine Sitzung. Er nimmt das Modset aus dem Log und den Verbrauch jeder
  Mod aus den Community-Daten (ravens-data) und zeigt beide Script-Limits als Balken: die sieben größten Mods
  farbig, die übrigen gemessenen Mods und den freien Rest; noch nicht gemessene Mods werden aufgeführt (Idee: Ben).
- findings.json: `session.game_version`, die Spielversion aus dem Log.

## [0.11.5] - 2026-12-07 (Mess-Workflow)

### Hinzugefügt
- Community-Daten: Der Maintainer kann eine nachweislich falsche Einsendung zurückziehen (`muninn data withdraw`,
  Kommentar `/withdraw <Grund>` im Issue); sie bleibt in der Historie und zählt nicht mehr, Status *withdrawn*.
- `muninn data watch` plant den Mess-Workflow von ravens-data aus einer Watchlist (Workshop-Autoren, Namensteile,
  Mods, Modlisten): die Mods, deren aktuelle Versionen noch keinen Wert haben, in Gruppen für je einen Runner.
  `muninn data body` schreibt den Issue-Text einer Messung.
- Einsendungen des Mess-Workflows (`github-actions[bot]`) sind im Index als `ci` markiert; der Maintainer prüft jeden
  Lauf, bevor er einsortiert wird.

### Geändert
- Repository: Der Ordner `analyser/` heißt jetzt `muninn/`, neben `Huginn/` (Go-Modul `github.com/ravens-arma/ravens/muninn`).

## [0.11.4] - 2026-12-06 (Messungen bestätigen)

### Hinzugefügt
- `muninn initcost -alone -skip-confirmed`: überspringt nur bestätigte Mods und misst die mit bisher einer Messung,
  um sie zu bestätigen (Idee: Ben). Die ravens-data-Seite zeigt die drei Arten zu messen und wann welche passt.

### Geändert
- `-skip-known` misst eine Mod erneut, wenn ihr Eintrag noch keinen eigenen Anteil hat (eingesendet mit Muninn
  0.11.2 oder älter).

## [0.11.3] - 2026-12-06 (eigener Anteil pro Mod)

### Hinzugefügt
- `muninn initcost -alone` misst neben der Mod mit allem, was sie braucht, auch ihren **eigenen Anteil**: was sie zu
  den benötigten Mods hinzufügt (Idee: Ben). Den Start mit nur diesen gibt es meist schon als Start einer anderen
  Mod; fehlende kommen dazu, jeder einmal. `initcost.json` enthält ihn als `own`, die Gemeinschaftsdaten speichern
  ihn, die ravens-data-Seite zeigt beide Werte (own, with needs), und Muninns Seite schätzt daraus den Platz des
  Modsets.
- `muninn initcost -read <Ordner> -complete` startet nur die Läufe, die einer früheren Messung fehlen.

## [0.11.2] - 2026-12-06 (KI-Kontext, bekannte Mods überspringen)

### Geändert
- Gemeinschaftsdaten: Die Version einer Mod heißt in `data/index.json` und `data/mods/<GUID>.json` jetzt
  `mod_version` (vorher `version`, leicht mit `game_version` zu verwechseln). Die vorhandenen Daten sind umgestellt;
  Muninn 0.11.1 und älter legt neue Messungen mit dem alten Namen ab, darum braucht der Workflow 0.11.2.

### Hinzugefügt
- `findings.json` beginnt mit einem Block `about`: was die Datei ist, wie man sie liest (Hinweise sind keine Urteile,
  `unknown` ist nicht das Spiel, Listen sind gekürzt), die wichtigsten Begriffe und eine vorgeschlagene Aufgabe, damit
  jede KI ohne weiteren Kontext etwas damit anfangen kann (Idee: Ben, nachdem Gemini weniger daraus gemacht hatte).
  Neu: `docs/AI.md` erklärt jedes Feld und jede Befund-ID; `about` verlinkt sie und `ADMIN.md` in derselben
  Muninn-Version.
- `muninn initcost -alone -skip-known` überspringt Mods, die die Gemeinschaftsdaten schon für dieselbe Spielversion,
  Mod-Version und Versionen der benötigten Mods haben (Idee: Ben). Muninn lädt dafür den öffentlichen Index herunter;
  es sendet nichts.

### Behoben
- `muninn initcost`: Ein erster Start, der viele Mods herunterlädt, läuft nicht mehr in das 10-Minuten-Zeitlimit
  (jeder neue Download verschiebt die Frist), und ein Start ohne Ergebnis wird als solcher gemeldet; `-alone` hört
  dann auf, statt mit unvollständigen Paketen zu messen.

## [0.11.1] - 2026-12-06 (Servername, Zeilenumbruch)

### Hinzugefügt
- Huginn schreibt den Namen des Servers einmal ins Log (`HGN 1 server name="..."`). Muninn zeigt ihn oben in
  `report.txt`, neben der Sitzung auf der Webseite und in der Überschrift der Diagramme; in `findings.json`, das zum
  Teilen gedacht ist, kommt er nie.
- Die Webseite kann lange Berichtszeilen umbrechen (Wrap lines, merkt sich der Browser).
- Die Workshop-Texte und -Bilder erwähnen die Gemeinschaftsdaten, mit einem neuen Screenshot von Muninns Bericht.

## [0.11.0] - 2026-12-06 (Gemeinschaftsdaten)

### Geändert
- Der Speicher heißt jetzt, was er ist: Der `Mem:`-Wert von `-logStats` zählt nur, was die Engine selbst erfasst,
  ein Vielfaches weniger als der Server-Prozess belegt (187 MB gegenüber 1,3 GB auf einem leeren Vanilla-Server).
  Bericht und Diagramm sagen das; der Wert taugt für den Verlauf.

### Hinzugefügt
- `muninn initcost -alone` misst jede Mod nur mit den Mods, die sie braucht, gegen einen Start ohne Mods: Werte, die
  nicht vom Rest des Modsets abhängen. Am Ende fragt Muninn, ob es sie mit den Gemeinschaftsdaten
  (github.com/ravens-arma/ravens-data) teilen soll, und öffnet das ausgefüllte Issue-Formular; Muninn selbst sendet nichts.
  `muninn data` prüft solche Messungen und legt sie ab (für den Workflow der Gemeinschaftsdaten).
- Muninn ordnet mehr Logmeldungen einer Mod zu: Eine Zeile, die mit einem Kürzel wie `[MCF]` beginnt, geht an die
  Mod, deren Skriptdateien es tragen (`MCF_*.c`), und ein Fehler ohne eigene Datei geht an die Datei, die die Engine
  gerade lud. Die neue Liste **errors while loading files** (und der Befund `load_errors`) zeigt diese Dateien mit
  den Mods, die sie mitliefern, etwa ein `Unknown class` in `AvailableActions.conf`, das 13 Mods mitliefern. Im
  Live-Log vom 6. Dezember 2026 waren so die lautesten Zeilen zugeordnet und zwei kaputte Konfigs sichtbar.
- `muninn initcost -limits` misst, wie viel Platz ein Modset unter beiden Skript-Grenzen noch lässt und welchen
  Anteil jede Mod belegt, mit einer Probe-Mod (RavensProbe), die Muninn nach den Mods lädt und vergrößert, bis der
  Server nicht mehr startet. Vanilla 1.9 lässt Platz für 4557 Probe-Typen, die Zahl aus dem BI-Ticket ARGF-881.
- `muninn initcost` schreibt auch `initcost.json` (Spiel- und Engine-Version, Summen, pro Mod Version,
  Startkosten und Anteile an den Skript-Grenzen; keine Pfade oder Servernamen), und die Webseite zeigt sie an:
  Datei wählen oder auf die Seite ziehen, dann erscheinen der freie Platz unter beiden Grenzen und eine sortierbare
  Tabelle mit Balken pro Mod.
- Skript-Grenzen: Muninn erkennt die beiden Engine-Grenzen, die sich alle Skripte eines Modsets teilen. Ein Absturz
  in `#InitGlobals`, nachdem die Skripte kompiliert wurden (zu viele verschiedene aufgerufene Funktionen und
  generische Typen, BI-Tracker ARGF-881), ergibt den Befund `script_limit_crash`; `Too many instructions per
  function` (zu viele statische Initialisierer) ergibt `init_budget_exceeded` mit der Zahl, die nicht mehr
  hineinpasste. STARTUP nennt die Grenze statt der zuletzt genannten Datei, die nicht die Ursache ist, und ein
  Absturz beim Start zählt jetzt als „did not start“. Die Admin-Anleitung erklärt beide, mit Quellen.
- Log-Meldungen um Huginns Hänger: Zu jedem Hänger listet der Bericht, was von 2 s davor bis zu Huginns Zeile
  geloggt wurde (Fehler und Exceptions zuerst, mit ihrer Zeit relativ zum Hänger), `findings.json` enthält sie als
  `log_around` (normalisiert und bereinigt), und die Ereignistabelle der Diagramme nennt die erste davon.
- `muninn compare` unterscheidet echte Änderungen von Rauschen: Jede Änderung gegenüber der ersten Sitzung bekommt
  einen 95-%-Bereich, berechnet durch Neuziehen der Sitzungen in Blöcken von etwa fünf Minuten, mit dem Urteil
  echt, im Rauschen oder zu wenige Werte.
- Trend: Ab drei Sitzungen zeigt `compare` jede Kennzahl als Sparkline über die Sitzungen, markiert Modset-Wechsel
  und listet die echten Änderungen zwischen benachbarten Sitzungen mit dem Modset-Wechsel davor.
- `findings.json` für `compare` (`"kind": "compare"`): Kennzahlen je Sitzung, Änderungen mit Bereichen und Urteilen,
  Modset-Wechsel und die Befunde `regression`, `improvement`, `load_differs` und `too_short`. Das Programm schreibt
  die Datei zusammen mit `report.txt` (`-o`, `-n`), die Seite speichert sie mit **Save findings.json**.
- Client-Messung (freiwillig): Spieler können in einem neuen Reiter **Huginn** der Spieloptionen
  **Leistungsdaten an den Server senden** einschalten (standardmäßig aus; 13 Sprachen). Ihr Spiel schickt dann
  einmal pro Minute eine Zusammenfassung (Frames, schlechtester Frame, lange Frames, langsamste Sekunde, Speicher);
  der Server prüft sie und schreibt eine `client`-Zeile. Jeder Join bekommt eine `player`-Zeile mit der Plattform.
  Admins können Client-Meldungen mit `"clients": false` in `huginn.json` ablehnen. Die Admin-Anleitung enthält
  einen kurzen Text auf Englisch und Deutsch, den man für die Spieler posten kann.
- Muninns Abschnitt **CLIENTS**: Joins nach Plattform und die meldenden Spieler unter Pseudonymen (player A, B, …),
  gegliedert nach Plattform (PC mit oder ohne Steam, Xbox, PlayStation) mit PC und Konsolen im direkten Vergleich,
  ihre FPS und Ruckel-Minuten, getrennt danach, ob der Server zur selben Zeit flüssig lief; Befunde `client_lag`,
  `server_lag_seen_by_clients`, `client_low_fps`, `consoles_struggle`, `pc_struggle`, `all_clients_struggle` und
  `client_reports_refused`, ein Block `clients` in `findings.json` (mit `by_platform` und `by_group`), ein Diagramm
  **Client FPS** mit Client-Ruckeln als Ereignisart (`muninn events -kind client`) und Client-Zeilen im Trend von
  `compare` (alle Clients, PC, Konsolen).

### Behoben
- Liefern mehrere Mods dieselbe Datei mit, ordnet Muninn eine Meldung jetzt wie beschrieben der zuletzt geladenen
  Mod zu; vorher nahm es die alphabetisch letzte.

## [0.10.1] - 2026-12-06 (Seitenlayout)

### Geändert
- Die Webseite hat ein neues Layout: eine Kopfleiste, die Auswahl als Karten, eine kompakte Leiste, sobald Logs
  geladen sind, und eine Werkzeugleiste, die oben stehen bleibt; die Längen für `findings.json` stehen in einem
  kleinen Menü. Seite und `chart.html` nutzen auf jedem Rechner JetBrains Mono (SIL Open Font License 1.1): Die
  Schrift gehört zur Seite (in `chart.html` eingebettet) und wird nicht von einem Schriftdienst geladen. Die
  Diagramme passen in schmale Fenster, und die Ereignistabelle scrollt für sich, statt die Seite zu verbreitern.
- Huginn ändert nur seine Versionsnummer.

## [0.10.0] - 2026-12-06 (Diagramme)

### Neu
- Diagramme: Die Webseite hat neben dem Bericht eine Ansicht **Charts**, `muninn -chart` schreibt dasselbe als eine
  Offline-Datei `chart.html`. FPS, Frame-Zeit, Spieler, KI, Entities, Huginns Ereignisse und Log-Meldungen pro
  Minute, ein Diagramm unter dem anderen auf einer gemeinsamen Zeitachse, mit den Werten aller Diagramme beim
  Überfahren mit der Maus, Zoom durch Ziehen, einer Ereignisspur und einer Ereignistabelle, gefiltert nach Art, Mod
  und Anzahl pro Minute (Spawn-Spam, Meldungsfluten).
- `report.txt` endet mit einem Abschnitt TIMELINE: eine Verlaufszeile pro Messwert über die Sitzung.
- `muninn events` listet die Ereignisse der Sitzung mit Uhrzeit, gefiltert nach Art, Mod, Anzahl pro Minute und
  Tageszeit.

### Geändert
- Huginn ändert nur seine Versionsnummer.

## [0.9.0] - 2026-12-06 (Messwerte anderer Mods)

### Neu
- Muninn liest die Performance-Zeilen anderer Mods. Ist ServerPerformanceByCryneX geladen, zeigt es deren
  FPS-Schätzungen als Zeitleiste mit den dynamischen Entities, der Frame-Zeit pro 1000 Entities und den FPS-Alarmen
  der Mod; auf einem Server ohne `-logStats` ist das die einzige FPS-Zeitleiste. Mods, die ihre eigene Arbeit als
  über dem Budget melden (Kova x ATAK), und BetterViewDistance ohne Netzwerk-Limit bekommen einen eigenen Abschnitt.
  `findings.json` enthält das unter `other_mods`, mit den Befunden `fps_from_other_mod`, `other_mod_alerts`,
  `mod_over_budget` und `bvd_no_network_limit`.
- `muninn compare` zeigt die CryneX-Werte jeder Sitzung (FPS-Median, 10. Perzentil, unter Last, Entities, Alarme,
  Over-Budget-Meldungen) und vergleicht Sitzungen ohne `-logStats`-Zeilen anhand dieser Werte.

### Geändert
- Ein fehlendes `-logStats` ist nur noch eine Warnung statt eines Problems, wenn ServerPerformanceByCryneX
  FPS-Werte liefert.

## [0.8.0] - 2026-12-06 (Startkosten)

### Neu
- Der Bericht hat einen Abschnitt STARTUP: wie lange der Server brauchte, bis er auf Spieler wartet, das
  Skriptmodul (Dateien, Klassen, statischer Speicher, Kompilierzeit), die Startphasen der Engine, die längsten
  Strecken ohne Logzeile und, falls der Start scheiterte, warum. `findings.json` enthält das unter `startup`, mit den
  Befunden `startup_failed` und `slow_startup`.
- `muninn compare` zeigt den Start jeder Sitzung und die Änderung gegenüber der ersten. Fügt man eine Mod hinzu oder
  nimmt sie heraus, zeigt das ihre Startkosten.
- `muninn initcost -config <Server-Config.json>` misst die Startkosten jeder Mod auf einem lokalen Dedicated Server:
  Es startet den Server je Mod einmal mit einer Kopie deiner Config ohne diese Mod und führt für jede die zusätzliche
  Kompilierzeit, Skriptdateien, Klassen, statischen Speicher und Weltladezeit auf. Es meldet auch, wenn das Modset
  gar nicht startet, mit dem Skriptfehler.
  - Modlisten (Mods, die nur andere Mods nachladen, etwa ein Modpack) werden als ihre einzelnen Mods gemessen,
    dazu ihr eigener Inhalt.
  - Das Rauschen kommt aus den Mods ohne Skripte; Kompilierzeit und Weltladezeit werden um den Versatz zwischen den
    Starts bereinigt.
  - Kommt das Szenario aus einer Mod, werden diese Mod und die Mods, die sie braucht, auf Vanilla Game Master Everon
    gemessen.
  - Die Mods, die der Server während der Messung heruntergeladen hat, werden am Ende gelöscht (`-keep-mods` behält
    sie); mit `-cache` nur die neuen. Vor `-cache` auf einen vorhandenen Ordner bitte die Admin-Anleitung lesen.
  - Getestet mit dem Linux-Dedicated-Server; die Windows-Version ist ungetestet.

## [0.7.0] - 2026-12-06 (Meldungen pro Mod, Mod-Pakete, huginn.json)

### Neu
- Muninn zählt die Warnungen, Fehler und Script-Exceptions im Log, beim Start (bis die Welt geladen ist) und im
  Betrieb, fasst wiederholte Meldungen zusammen und nennt die lautesten mit ihrer Rate pro Minute (neuer Abschnitt
  MESSAGES). Neue Befunde: `script_exceptions`, `log_flood`, `startup_errors`, `mods_unknown`; `-messages` (und ein
  Feld auf der Seite) legt fest, wie viele Meldungsgruppen `findings.json` aufführt.
- `-addons <Ordner>` (auf der Seite: „Optional: choose a mod folder“) liest die Pakete des Modsets aus dem
  addons-Ordner des Servers oder dem Workshop-Download-Ordner des Spiels: Der Bericht führt jede Mod mit Version,
  Skriptdateien und den Mods, die sie brauchen, und ordnet Meldungen der Mod zu, aus der sie kommen (über
  Skriptpfad, Exception-Stack, `$Mod:`-Pfad oder Ressourcendatei). Gelesen werden nur Köpfe und Dateilisten, wenige
  KB auch bei Paketen von mehreren GB.
- Huginns Einstellungsdatei `huginn.json` im Ordner `profile` des Server-Profils, beim ersten Start mit allem
  eingeschaltet geschrieben: Hänger-Zeilen, Entity-Zählung (oder ihr Abstand), Ereigniszählung oder die beteiligten
  Mods bei Hängern lassen sich abschalten. Huginn schreibt die wirksamen Einstellungen ins Log, Muninn zeigt sie.

### Geändert
- `findings.json` schwärzt Spielernamen, IDs und Benutzerordner in Meldungstexten.

## [0.6.1] - 2026-12-06 (Webseite lädt neue Versionen sofort)

### Behoben
- Die Webseite konnte nach einem Release noch eine Weile die vorige Version zeigen (Browser behielten die alten
  Dateien, GitHub Pages erlaubt 10 Minuten Cache). Ihre Dateien werden jetzt mit dem Commit des Releases in der
  Adresse geladen, sodass eine neue Version beim nächsten Besuch erscheint. Muninns Ausgabe ist unverändert; Huginn
  ändert nur seine Versionsnummer.

## [0.6.0] - 2026-12-06 (report.txt und findings.json)

### Neu
- Muninn schreibt `report.txt` (den ausgegebenen Bericht) und `findings.json` in den aktuellen Ordner oder in den
  mit `-o` angegebenen; `-n` schreibt keine Dateien. Auf der Webseite speichert „Save findings.json“ die Datei für
  eine einzelne Sitzung. `-intervals` und `-hitches` (auf der Seite: zwei Felder neben dem Knopf) legen fest, wie
  viele schlechteste Intervalle und Hänger sie auflistet, standardmäßig 10.
- `findings.json` ist eine kompakte Zusammenfassung für KI-Assistenten: Zeitraum, Startparameter, Modset,
  Frame-Zeiten mit den schlechtesten Intervallen und ihren Zeilennummern, Huginns Hänger mit Ereignissen und Mods,
  Entities pro Addon und Befunde mit ID, Schweregrad, Text und Belegen. Zum Teilen gedacht: keine Spielernamen,
  kein Roh-Log, Pfade auf den letzten Ordner gekürzt, Passwörter und Adressen entfernt.
- Neue Befunde neben den Hinweisen zu Startparametern: hoher Hänger-Anteil, deutliche Entity-Last, Hänger, die mit
  Spawns zusammenfallen, und Mods, deren Entities stetig wachsen.

### Geändert
- Der Bericht verbirgt Server-Adressen (`-publicAddress`, `-bindIP` und ähnliche) wie schon Passwörter.

## [0.5.0] - 2026-12-06 (Ereignisse rund um Hänger)

### Neu
- Huginn zählt, was rund um einen Hänger passiert: Joins, Disconnects, Spieler-Spawns, Charakter-Spawns
  (KI eingeschlossen), Tode und neu registrierte editierbare Entities (Game-Master-Platzierungen, KI-Gruppen,
  Kompositionen). Die Hängerzeile nennt, was in den Hänger-Frames selbst (`evh=`) und in den 10 s davor (`ev10=`)
  passiert ist, die Minutenzeile zählt pro Minute (`ev=`).
- Huginn nennt die an einem Hänger beteiligten Mods (`evmods=`): die Mods, die die Prefabs der in den
  Hänger-Frames gespawnten, getöteten oder registrierten Entities definieren oder verändern. Nachgeschlagen wird
  nur bei einem Hänger; sonst kostet das Zählen eine Addition pro Ereignis. Eine Mod, die per Skript unveränderte
  Vanilla-Prefabs spawnt, bleibt unsichtbar: Wer einen Spawn ausgelöst hat, verrät die Engine nicht billig.
- Muninn zeigt diese Ereignisse unter jedem Hänger, listet die am häufigsten beteiligten Mods, warnt, wenn die
  meisten Hänger mit Spawns zusammenfallen, und summiert die Ereignisse der Sitzung.

## [0.4.0] - 2026-12-06 (Entities pro Mod)

### Neu
- Huginn zählt die dynamischen Entities der Welt pro Addon (`HGN 1 ents ...`), alle 5 Minuten und direkt nach
  einem Hänger. Eine Entity zählt für das Addon, das ihr Prefab definiert; Entities, die eine Mod aus
  Vanilla-Prefabs spawnt, zählen als Vanilla. Die Zahlen sind deshalb ein Hinweis, kein Beweis. Die Zählung
  verteilt sich auf etwa 17 s (eine Kachel der Karte pro Frame); auf Kunar mit 23.500 Entities kostete ihr
  teuerster Frame 1 ms.
- Huginn schreibt beim Start die geladenen Addons ins Log (`HGN 1 addon guid=... id=...`).
- Muninn zeigt im Abschnitt HUGINN die Entities pro Addon (erste gegen letzte Zählung, Zuwachs pro Stunde), die
  Entities neben jedem Hänger und in `muninn compare` die größten Addons pro Sitzung. Fehlen die Addon-Zeilen der
  Engine (etwa mit `-logLevel warning`), nimmt Muninn die Addon-Liste von Huginn.

### Behoben
- Muninn zählte jedes Addon im `-addonsDir` des Servers als geladen: Die Engine listet zuerst alle unter
  `Available addons:` und erst danach das Modset unter `Loaded addons:`. Muninn nimmt jetzt die zweite Liste.
  Damit stimmen die Zahl der Addons und der Modset-Vergleich in `muninn compare` auch auf Servern mit weiteren
  Downloads im Addon-Ordner (Testserver: 243 vorhanden, 11 geladen).

### Geändert
- Muninns Hänger-Liste schreibt „AI soldiers“: Huginns `ai=` zählt aktive KI-Soldaten, genau wie `AIChar` in den
  `-logStats`-Zeilen (mit einem gespawnten Trupp auf dem Testserver geprüft). Die Admin-Anleitung erklärt den
  Unterschied zu `AI`, das auch KI-Gruppen und Fahrzeug-Agenten zählt.

## [0.3.0] - 2026-12-05 (Muninn im Browser)

### Neu
- Muninn als Webseite: https://ravens-arma.github.io/ravens/. Eine `console.log`, mehrere davon oder einen Log-Ordner
  auswählen (oder auf die Seite ziehen); der Bericht gleicht dem des Programms Zeichen für Zeichen. Die Logs werden
  im Browser gelesen und nie hochgeladen: Die Sicherheitsrichtlinie der Seite (Content Security Policy) erlaubt
  Anfragen nur an die eigene Seite. Die Seite zeigt Version, Commit und die SHA-256-Prüfsumme der
  WebAssembly-Datei, die sie ausführt.
- Muninn zum Herunterladen für Windows, Linux und macOS (amd64, arm64) mit SHA256-Prüfsummen auf der
  Release-Seite bei GitHub, ab 0.2.0; ab 0.3.0 baut GitHub die Programme, die Webseite und das Release aus dem Tag.
- Jeder Push wird bei GitHub geprüft: Formatierung, vet, Tests nativ und als WebAssembly, und ein Abgleich, dass
  die Web-Fassung genau das ausgibt, was das Programm ausgibt.

### Geändert
- Huginn hat keine eigenen Änderungen; seine Version folgt der gemeinsamen Ravens-Nummer.

## [0.2.0] - 2026-12-05 (Hänger-Erkennung)

### Neu
- Huginn erkennt Hänger: ein Frame von 100 ms oder mehr, der mindestens dreimal so lang ist wie die normale
  Frame-Zeit, ab 30 s nach dem Start. Eine Zeile pro Hänger-Ereignis mit dem schlimmsten Frame, der Zahl der
  Hänger-Frames innerhalb von 5 s, der normalen Frame-Zeit, Spielern und aktiver KI sowie dem schlimmsten Frame und
  der Frame-Zahl jeder Sekunde von 30 s davor bis 5 s danach. Höchstens eine Zeile alle 10 s und 60 pro Stunde; die
  Minutenzeile zählt alle Ereignisse (`hitches=`) und die unterdrückten Zeilen (`hsup=`).
- Muninn listet die Hänger im Abschnitt HUGINN auf, die schlimmsten zuerst, mit dem Zeitpunkt des ersten
  Hänger-Frames, Spielern, KI und dem schlimmsten Frame der 30 s davor.
- `muninn version` zeigt die Ravens-Version.
- Admin-Anleitung (`docs/ADMIN.md`), README, MIT-Lizenz.
- Testserver: `DEFINES` in `tools/run-server.sh` gibt Skript-Definitionen weiter (`-scrDefine`); `HGN_TEST` kompiliert
  Test-Hänger, die absichtlich Frames aufhalten. Nie auf einem Live-Server verwenden.

### Geändert
- Das Design-Dokument heißt jetzt `docs/DESIGN.md` (vorher `docs/CONCEPT.md`) und beschreibt die Versionierung.
- `self` in Huginns Minutenzeile umfasst jetzt die Zeit für alle eigenen Zeilen, auch die Hänger-Zeilen.

## [0.1.0] - 2026-12-05 (erstes Analyse-Programm und Frame-Sampler)

### Neu
- Muninn liest die `console.log` einer Sitzung: beide Zeitstempel-Formate, den Log-Kopf, die Kommandozeile
  (Passwörter ausgeblendet), die geladenen Addons und die `-logStats`-Zeilen der Engine.
- Bericht: längster Frame pro Intervall (Median, p95, p99, schlimmster Wert), Anteil der Intervalle mit einem Frame
  von 100 ms oder mehr, FPS im Verhältnis zur `-maxFPS`-Grenze, Spitzenlast, dynamische Entities und die Frame-Zeit
  pro 1000 Entities, Speicherverlauf und die schlimmsten Intervalle nach längstem Frame.
- Prüfung der Startparameter gegen den Log-Inhalt: fehlendes oder zu grobes `-logStats`, `-logStats 0`, `-logStats`
  ohne Wert (jede Sekunde), `-logLevel warning` und höher, Zeitstempel ohne Datum.
- `muninn compare` für zwei oder mehr Sitzungen (oder einen Log-Ordner mit allen Sitzungen): Frame-Zeit, Hänger und
  Last pro Sitzung, Änderungen gegenüber der ersten, Addon-Unterschiede, Warnungen bei ungleicher Last oder wenigen
  Messwerten.
- Huginn 0.1.0, ein Server-System, das jeden Frame mit der Uhr misst und eine Startzeile, eine Zusammenfassung pro
  Minute (Frames, schlimmster Frame, Frames von 50 und 100 ms oder mehr, eigene Zeit) und eine Stoppzeile schreibt.
  Muninn liest sie im Abschnitt HUGINN.
