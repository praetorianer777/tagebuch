# Changelog

## [Unreleased]

## [0.1.0] - 2026-12-11

### Added

- Aufnehmen am Handy als PWA, auch ohne Netz: Aufnahmen warten im Browser und werden hochgeladen, sobald der
  Server erreichbar ist.
- Abschreiben mit Whisper über einen OpenAI-kompatiblen Dienst (speaches, whisper.cpp).
- Einordnen mit Ollama (`qwen3.5:4b`): Titel, Stimmung (positiv, negativ, informativ), ob es die Familie betrifft,
  erwähnte Familienmitglieder; die Beziehung bestimmt eine feste Wortliste.
- Prüfen und bestätigen; bestätigte Einträge zusätzlich als Markdown-Datei neben der Aufnahme.
- Mehrere Konten: jedes Tagebuch ist privat, einzelne Einträge lassen sich für die Familie freigeben. Konten legt
  ein Admin an.
- Docker-Image für amd64 und arm64 unter `ghcr.io/praetorianer777/tagebuch`, dazu eine Compose-Datei mit
  speaches und Ollama.
