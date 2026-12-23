# GoreGraph in wenigen Minuten

Du hast GoreGraph schon mit Codex oder Claude Code verbunden? Dann behalte
die Verbindung. Ein zusätzliches Plugin brauchst du dafür nicht.

## 1. Im Projekt prüfen

Öffne das Terminal im Ordner mit deiner `go.mod`, `package.json`, `pom.xml`
oder einer anderen [unterstützten Projektdatei](scip-indexers.md).
Der Punkt steht für diesen Ordner. Beide Befehle lesen nur.

```sh
goregraph help quickstart
goregraph setup .
```

Fehlt der Befehl `setup`? Auch ältere Ausgaben heißen **1.4.5**.
Prüfe mit `goregraph setup --help`, ob deine Installation die Funktion kennt.
Für die [Installation](../README.md#installation) aus dem aktuellen Quellcode
führst du `go install ./cmd/goregraph` im **GoreGraph-Repository** aus.
Prüfe anschließend `goregraph watch status .`. Bei `Supervised: true`
übernimmt der Watcher eine neue Programmdatei am selben Pfad nach dem
laufenden Update automatisch. Bei älteren, nicht überwachten Watchern
nutze `goregraph watch restart <Pfad>` mit dem Ordner aus der Zeile `Root`.
Falls dein MCP-Client noch die alte Ausgabe nutzt, starte ihn neu.

## 2. Einmal einrichten

**Du möchtest die normale Codeanalyse nutzen?** Wenn `setup` einen laufenden
Projekt- oder Workspace-Watcher meldet, kannst du direkt zu Schritt 3.
Sonst starte ihn mit `goregraph setup . --watch`. Wer nur eine einmalige
Momentaufnahme braucht, kann dafür `goregraph build all .` verwenden.

**Du möchtest genauere Verweise zwischen Symbolen?** Dafür gibt es SCIP.
Wenn `setup` einen fehlenden Indexer meldet, installiere das gewünschte Werkzeug
mit dem angezeigten Befehl und prüfe erneut mit `goregraph setup .`.

Gib nur vertrauenswürdige Projekte und Werkzeuge frei. Die Indexer können
Projektskripte ausführen, Dateien ändern und Abhängigkeiten herunterladen.
Die Freigabe gilt auch für spätere Änderungen und Branchwechsel in diesem Ordner.

```sh
goregraph setup . --enable-scip --watch
```

Bestätige die Rückfrage mit `y`.
Das nutzt einen vorhandenen Watcher oder startet einen. Die Freigabe gilt
nur für dieses Projekt. Nach Änderungen aktualisiert der Watcher die Verweise
automatisch. Du musst keine SCIP-Datei erzeugen oder importieren.

## 3. Im Alltag

- **Code verstehen** – Frage deinen verbundenen Assistenten zum Beispiel
  „Wo wird die Anmeldung geprüft und welche Tests decken sie ab?“
  Für die erste Verbindung gibt es die [Plugin-Anleitung](agent-plugins.md).
- **Folgen einer Änderung prüfen** – Ersetze den Beispielpfad in
  `goregraph affected . --file src/login.ts` durch eine eigene indexierte Datei.
  Du erhältst mögliche Abhängigkeiten und Tests als JSON. Die Tests laufen dabei nicht.
- **Übersicht öffnen** – `goregraph dashboard open .` öffnet den vorhandenen Bericht.

## Woran erkenne ich, dass es läuft?

| Anzeige bei `goregraph setup .` | Bedeutung und nächster Schritt |
| --- | --- |
| `disabled` | SCIP ist ausgeschaltet. Die normale Analyse funktioniert weiterhin. |
| `pending` oder `running` | Die Verarbeitung steht an oder läuft. Prüfe später erneut. |
| `ready` | Die Verweise sind aktuell. GoreGraph nutzt passende Treffer automatisch. |
| `stale`, `missing` oder `failed` | Lies den angezeigten Grund und prüfe Werkzeuge und Watcher mit `goregraph watch status .`. |

Bei einem fehlenden oder veralteten Index hilft `goregraph doctor .`.
Das Dashboard zeigt den Stand der letzten Erstellung. Den aktuellen SCIP-Status
siehst du mit `goregraph setup .`.

**SCIP wieder ausschalten** – `goregraph setup . --disable-scip` widerruft
die Freigabe. Der normale Watcher läuft weiter.

[Alle Befehle](../COMMANDS.md) · [Automatisches SCIP](scip.md) · [Änderungsfolgen](affected.md) · [Teamzugriff](team.md)
