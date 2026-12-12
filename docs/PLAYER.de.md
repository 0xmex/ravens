# Huginn für Spieler: "Leistungsdaten an den Server senden"

English version: [PLAYER.md](PLAYER.md). Für Server-Admins: [ADMIN.md](ADMIN.md) (englisch).

Auf dem Server, auf dem du spielst, läuft **Huginn**, ein Teil von Ravens: ein Werkzeug, mit dem Admins herausfinden,
warum ein Server ruckelt. Diese Seite erklärt:

- was Huginn über dich aufzeichnet,
- was dein Spiel sendet, wenn du die Einstellung einschaltest,
- was jede Zeile im Log des Servers bedeutet.

## Warum wir fragen

"Es ruckelt" kann drei ganz verschiedene Ursachen haben:

1. **Der Server** ist überlastet (zu viel KI, eine schwere Mod, sich stapelnde Entities). Alle leiden, und nur der
   Admin kann es beheben.
2. **Dein Spiel** kommt nicht hinterher (Hardware, Grafikeinstellungen, Skripte einer Mod auf deiner Seite). Der
   Server läuft flüssig, aber dein Bild ruckelt.
3. **Deine Verbindung** verliert Pakete oder hat Ping-Spitzen (WLAN, dein Anbieter, der Weg zum Server).

Vom Server allein sieht ein Admin nur die erste Ursache und die halbe dritte. Teilst du die Leistung deines Spiels,
kann der Admin deine Minute neben die des Servers legen und die Ursachen auseinanderhalten. Ein Beispiel: "Spieler B
ruckelte um 21:14, während der Server mit 60 FPS lief" deutet auf Ursache 2, nicht auf den Server. Ein paar Spieler
mit eingeschalteter Einstellung reichen, um das Muster eines Abends zu sehen.

## So schaltest du es ein

1. Öffne im Spiel die **Einstellungen**, Reiter **Huginn**. Den Reiter gibt es nur, wenn du mit Huginn spielst.
2. Schalte **Leistungsdaten an den Server senden** ein (im englischen Spiel: "Share performance with the server").
   Standardmäßig ist es aus.

Was dann passiert:

- Die Einstellung wirkt ab der nächsten Minute. Du kannst sie jederzeit wieder ausschalten.
- Huginn merkt sich deine Wahl in `huginn_client.json` im Profilordner deines Spiels. Die Datei enthält nur diese
  eine Einstellung. Huginn braucht sie, weil das Spiel die Einstellungen einer Mod vergisst, sobald das Hauptmenü ohne
  Mods angezeigt wird.
- Nach dem Beitritt wartet dein Spiel 30 Sekunden (Laden), bevor es misst. Die erste Meldung kommt also etwa
  anderthalb Minuten nach dem Beitritt beim Server an.

## Was dein Spiel sendet (nur mit eingeschalteter Einstellung)

Einmal pro Minute schickt dein Spiel eine kurze Zusammenfassung dieser Minute an den Server, auf dem du spielst:

| Wert | Bedeutung |
| --- | --- |
| Sekunden | wie lange gemessen wurde, normalerweise 60 |
| Frames | wie viele Bilder dein Spiel in dieser Zeit gezeichnet hat (Frames ÷ Sekunden = deine FPS) |
| längster Frame | der längste einzelne Frame in Millisekunden: ein Ruckler, den du merkst |
| Frames ab 50 / 100 ms | wie oft dein Spiel leicht oder deutlich geruckelt hat |
| wenigste Frames in einer Sekunde | deine schlechteste Sekunde der Minute |
| Speicher | der Speicher deines Spiels in MB, nur wenn das Spiel ihn meldet (PlayStation ja, PC unter Proton nein, andere noch nicht geprüft) |
| Ping | deine Umlaufzeit zum Server, Mittel und schlechtester Wert, in Millisekunden |
| Upload-Verlust | Anteil deiner Pakete zum Server, die verloren gingen oder zu spät kamen, Mittel und schlechtester Wert, in Prozent |

Dein Spiel sendet **nichts anderes**:

- keinen Namen, kein Steam-, Xbox- oder PlayStation-Konto;
- keine Hardware-Angaben, Grafikeinstellungen, Position, Chat oder sonstige Daten.

Auf deinem Bildschirm erscheint nichts, und außer der Einstellungsdatei wird nichts auf deinem Rechner gespeichert.
Was das dein Spiel und deine Verbindung kostet, steht unter
[Auswirkung auf dein Spiel und deine Verbindung](#auswirkung-auf-dein-spiel-und-deine-verbindung).

Der Server prüft jede Meldung, bevor er sie aufschreibt:

- höchstens eine Meldung pro Spieler alle 50 Sekunden;
- nur plausible Werte.

Meldungen, die durchfallen, werden nicht geschrieben, nur gezählt (siehe `drop=` unten).

## Auswirkung auf dein Spiel und deine Verbindung

**Dein Spiel (CPU):**
- Mit geladenem Huginn zählt dein Spiel ständig seine eigenen Frames, egal ob die Einstellung an oder aus ist: Pro
  Frame liest es die Uhr und macht ein paar Additionen und Vergleiche.
- Es legt keine Objekte an, schreibt keine Dateien und zeichnet nichts.
- Mit eingeschalteter Einstellung liest es außerdem einmal pro Sekunde Ping und Verlust deiner Verbindung. Diese
  Zahlen führt das Spiel ohnehin, es sind dieselben wie in seiner eigenen Netzwerkstatistik.

Das liegt weit unter allem, was du an den FPS merken könntest: Ein Frame deines Spiels leistet tausendfach mehr Arbeit.

**Deine Verbindung:**
- Mit ausgeschalteter Einstellung sendet Huginn nichts.
- Mit eingeschalteter Einstellung schickt dein Spiel zwei kleine Nachrichten pro Minute an den Server: zusammen
  11 Zahlen, samt Netzwerk-Overhead deutlich unter einem Kilobyte pro Minute. Das Spiel selbst tauscht jede Sekunde
  weit mehr mit dem Server aus.
- Der Server schickt für Huginn nichts zurück. Huginn hat keine Nachrichten vom Server an die Spieler und ändert
  nichts an dem, was das Spiel an dich sendet.

**Der Server, auf dem du spielst:**
- Huginn misst dort auch und schreibt seine eigenen Kosten ins Log (`self=`, Millisekunden pro Minute).
- Auf einem Testserver am 12. Dezember 2026 mit zwei Spielern (ein PC, eine PlayStation) waren das 0 bis 18 ms pro
  Minute, höchstens 0,03 % der Zeit des Servers.
- Huginn beobachtet nur. Es stoppt, ändert oder bremst keine anderen Mods.

## Was der Server ohnehin aufzeichnet (mit oder ohne Einstellung)

Der Server kennt seine eigenen Verbindungen. Deshalb schreibt Huginn für jeden Spieler diese Zeilen:

- **Beim Beitritt:** deine Spielernummer dieser Sitzung und deine Plattform (PC mit Steam, PC ohne Steam, Xbox,
  PlayStation).
- **Jede Minute:** deine Verbindung, wie der Server sie sieht, also Ping und verlorene Pakete auf dem Weg vom Server
  zu dir.
- **Zählungen ohne Namen:** Beitritte, Tode und Spawns pro Minute, und wie viele Spieler online waren, als der Server
  hing.

## Was die Zeilen im Log bedeuten

Huginn schreibt nur Zeilen, die mit `HGN 1` beginnen, in die normale Logdatei des Servers (`console.log`). Hier die
Zeilen, die Spieler betreffen, mit Beispielwerten.

```
HGN 1 player id=3 plat=STEAM
```
Ein Spieler ist beigetreten. `id` ist die Nummer, die der Server jedem Spieler für diese Sitzung gibt (nicht dein
Konto, und beim nächsten Mal vielleicht eine andere). `plat` ist die Plattform, wie der Server sie kennt: `STEAM` (PC
mit Steam), `NONE` (PC ohne Steam), `XBOX`, `PSN` (PlayStation).

```
HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1
```
Die Verbindung von Spieler 3 in der letzten Minute, vom Server gemessen, für jeden Spieler:

| Feld | Bedeutung |
| --- | --- |
| `s` | gemessene Sekunden |
| `rtt`, `rttmax` | mittlere und schlechteste Umlaufzeit (Ping) in ms |
| `loss`, `lossmax` | mittlerer und schlechtester Anteil in % der Pakete vom Server an dich, die verloren gingen oder zu spät kamen |
| `lossy` | Sekunden mit 5 % Verlust oder mehr |
| `spikes` | Sekunden mit einer Ping-Spitze (doppelter üblicher Ping und 100 ms mehr) |

```
HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12
```
Eine Sekunde, in der die Hälfte der Spieler oder mehr gleichzeitig eine Ping-Spitze oder Paketverlust hatte. Kein
Spieler wird genannt. Diese Zeile deutet auf das Netz des Servers oder den Weg dorthin, nicht auf einen einzelnen
Spieler.

```
HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 rtt=24 rttmax=61 uloss=0.3 ulossmax=4
```
Die Zusammenfassung, die dein Spiel geschickt hat, nur mit eingeschalteter Einstellung:

| Feld | Bedeutung |
| --- | --- |
| `s` | gemessene Sekunden |
| `frames` | gezeichnete Frames (3540 in 60 s = 59 FPS) |
| `worst` | längster Frame in ms |
| `n50`, `n100` | Frames ab 50 und ab 100 ms |
| `low` | wenigste Frames in einer vollen Sekunde |
| `mem` | Speicher deines Spiels in MB, nur wenn es ihn meldet |
| `rtt`, `rttmax` | dein Ping, wie dein Spiel ihn sieht, Mittel und schlechtester Wert, in ms |
| `uloss`, `ulossmax` | deine Pakete zum Server, die verloren gingen oder zu spät kamen, Mittel und schlechtester Wert, in % (die Richtung, die der Server nicht sieht) |
| `drop` | abgelehnte Meldungen seit der letzten Zeile (zu früh oder unplausible Werte) |

## Wer es sieht

- Nur die Admins des Servers, auf dem du spielst. Die Zeilen stehen in den Logdateien dieses Servers, die die Admins
  wie jedes andere Log aufbewahren oder löschen.
- Ravens und seine Entwickler bekommen nichts. Huginn sendet nirgendwohin, außer von deinem Spiel an den Server, auf
  dem du spielst.
- Admins lesen das Log mit Muninn, dem Analysewerkzeug von Ravens, auf der Webseite https://ravens-arma.github.io/ravens/ oder als Programm
  ([wie Admins es nutzen](ADMIN.md#3-running-muninn), englisch). Auf der Webseite bleibt das Log im Browser des
  Admins und wird nicht hochgeladen; die Seite zeigt selbst, wie man das prüft.
- Muninns Bericht zeigt nie deine Nummer oder einen Namen: Er nennt die Spieler "player A", "player B", … in der
  Reihenfolge ihrer ersten Meldung. Was der Bericht des Admins über die Spielermeldungen sagt, steht in der
  Admin-Anleitung unter [Client probe](ADMIN.md#client-probe-players-opt-in) (englisch).

## Wie anonym ist das?

**Was der Server ohnehin über dich weiß.** Wenn du dich verbindest, schreibt das Spiel selbst, ohne Huginn, in
dasselbe Log:
- deinen Spielernamen;
- die Identity-ID deines Kontos;
- die ID deines Plattformkontos (bei Steam-Spielern die Steam-ID, über BattlEye).

Außerdem kennt der Server deine IP-Adresse, weil du mit ihm verbunden bist. Das ist auf jedem Reforger-Server so.

**Was Huginn dazu schreibt.** Nichts davon. Seine Zeilen enthalten nur:
- die Spielernummer, die das Spiel dir für diese Sitzung gegeben hat;
- deine Plattform;
- Zahlen zu Frames und Verbindung.

Huginn sammelt also weniger über dich, als das Spiel ohnehin protokolliert, und das in einer festen, dokumentierten
Form. Seine Zeilen allein verraten nicht, wer du bist. Ein Admin, der das rohe Log liest, kann die Nummer über die
Beitrittszeilen des Spiels deinem Namen zuordnen; er sieht ohnehin, wer auf seinem Server ist. Muninns Bericht, die
Datei, die Admins meist weitergeben oder einer KI geben, enthält weder Namen noch Nummern, nur "player A",
"player B", …

**Neu beitreten.** Die Nummer stammt vom Spiel, nicht von Huginn, und Huginn merkt sich zwischen zwei Verbindungen
nichts über dich. Verlässt du den Server und trittst wieder bei, kann das Spiel dir eine neue Nummer geben (auf einem
Testserver am 9. Dezember 2026 gesehen: ein erneuter Beitritt nach zwei Minuten bekam die nächste Nummer). Muninn zeigt
dich dann als zwei Spieler. Auch zwischen Tagen verbindet nichts deine Sitzungen: Die Nummer beginnt mit jedem
Serverstart neu.

## Was es dem Admin sagt

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="player-chart-dark.png">
  <img src="player-chart.png" alt="Muninns Diagramme für einen Beispielabend mit 30 Spielern: ein Server-Einbruch von 20:13 bis 20:19, bei dem die FPS aller Spieler mitfallen und der Hintergrund von Gelb nach Rot geht, und ein Einbruch nur der 13 PlayStation-Spieler um 20:31, während der Server flüssig läuft">
</picture>

*Ein Beispielabend (erfundene Daten) mit 30 Spielern: 15 am PC (Steam), 13 auf PlayStation, 2 auf Xbox.*

- **Ab 20:13 ist der Server überlastet.** Seine FPS fallen von 60 auf 7, und die FPS aller Spieler gehen mit
  herunter.
- **Der Hintergrund zeigt, wie stark die Spieler es merken:**
  - Grün: gar nicht;
  - Gelb: leicht;
  - Orange: deutlich;
  - Rot und schraffiert: Das Spiel selbst wird langsamer, weil die Frames des Servers länger als 100 ms dauern.
- **Um 20:31 brechen nur die PlayStation-Spieler für zwei Minuten ein.** Der Server und die PC- und Xbox-Spieler
  laufen derweil flüssig, und der Hintergrund bleibt grün. Die Ursache liegt bei den Konsolen, nicht beim Server.

Ohne die Meldungen der Spieler sähe der Admin nur den Server-Einbruch um 20:13. Der Konsolen-Einbruch um 20:31 bliebe
unsichtbar.

Was die Meldungen sonst noch zeigen:

- **Dein Spiel ruckelt, während der Server flüssig läuft:** Die Ursache liegt auf deiner Seite (Hardware,
  Einstellungen, Skripte von Mods auf dem Client). Der Admin kann es dir sagen oder sehen, dass eine Mod alle Spieler
  einer Plattform trifft.
- **Dein Spiel und der Server ruckeln gleichzeitig:** Der Server ist die Ursache, und der Admin muss handeln.
- **Hoher Upload-Verlust oder Ping-Spitzen nur bei dir:** deine Verbindung. **Bei vielen Spielern gleichzeitig:** das
  Netz des Servers.
- **PC und Konsolen nebeneinander:** ob ein Problem nur Konsolen trifft (oft wegen ihrer schwächeren Hardware) oder
  alle.

## Ausschalten

- **Als Spieler:** Schalte **Leistungsdaten an den Server senden** im Reiter Huginn aus. Das wirkt ab der nächsten
  Minute. Lösche `huginn_client.json` in deinem Profilordner, wenn auch die Einstellungsdatei weg soll.
- **Als Admin:** `"clients": false` in `huginn.json` lässt den Server alle Client-Meldungen ignorieren (siehe
  [huginn.json](ADMIN.md#huginnjson) in der Admin-Anleitung, englisch).
