# Änderungen

Alle nennenswerten Änderungen an Ravens stehen hier.
Das Format folgt [Keep a Changelog](https://keepachangelog.com/de/1.1.0/).
Versionen: `<Reforger-Minor>.<Feature>.<Patch>` ab der ersten öffentlichen Version, `0.x.y` während der Entwicklung.
Huginn (Mod) und Muninn (Analyse-Programm) haben eine gemeinsame Versionsnummer und erscheinen zusammen.
Englische Fassung: [CHANGELOG.md](CHANGELOG.md).

## [Unveröffentlicht]

### Neu
- Muninn zum Herunterladen für Windows, Linux und macOS (amd64, arm64) mit SHA256-Prüfsummen auf der
  Release-Seite bei GitHub, ab 0.2.0.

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
