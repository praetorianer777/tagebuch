# Tagebuch

Ein gesprochenes Tagebuch: am Handy aufnehmen, der Server schreibt ab und ordnet ein, du bestätigst.

1. **Aufnehmen** in der Web-App (PWA) am Handy. Die Aufnahme liegt zuerst im Browser (IndexedDB) und wird
   hochgeladen, sobald der Server erreichbar ist – ohne Netz geht nichts verloren.
2. **Abschreiben** mit Whisper über einen OpenAI-kompatiblen Dienst (speaches, lokal; oder jeder andere mit
   `/v1/audio/transcriptions`).
3. **Einordnen** mit einem Sprachmodell in Ollama (Standard `qwen3.5:4b`): Titel, Stimmung (positiv, negativ,
   informativ), ob es die Familie betrifft, und die erwähnten Familienmitglieder. Die Beziehung („Uroma“ →
   Urgroßmutter) bestimmt eine feste Wortliste, nicht das Modell – das hat in `eval/` die Generationen
   verwechselt. Was die Liste nicht erkennt („Greta“, „der Kleine“), steht auf „unbekannt“.
4. **Prüfen und bestätigen**: Text korrigieren, Stimmung und Personen anpassen, bestätigen.

Mehrere Personen: jede hat ein eigenes Konto und ein eigenes Tagebuch. Einträge sind privat – auch Admins sehen
sie nicht – und lassen sich einzeln für die Familie freigeben; bestätigte freigegebene Einträge aller Konten stehen
unter „Familie“. Konten legt ein Admin in der App an (⚙ oben rechts).

Abgearbeitet wird immer nur ein Eintrag zur Zeit, damit ein Server ohne Grafikkarte benutzbar bleibt.

## Daten

Alles liegt im Datenverzeichnis:

- `tagebuch.db` – SQLite, der Index für die App
- `journal/<Konto>/<Jahr>/<Datum>_<Uhrzeit>_<Zufall>.webm` – die Aufnahme
- `journal/<Konto>/<Jahr>/<Datum>_<Uhrzeit>_<Zufall>.md` – bestätigte Einträge als Markdown mit YAML-Kopf (Autor,
  Stimmung, Familie, geteilt, Personen mit Beziehung), lesbar auch ohne diese App

Die Stimmungswerte in der Datenbank (`positive`, `negative`, `informative`) sind dieselben wie bei den Geschichten
in GoTree, damit eine spätere Übergabe ohne Umrechnung geht.

## Betrieb

Mit dem fertigen Image (`ghcr.io/praetorianer777/tagebuch`, amd64 und arm64): `docker-compose.yml` und
`env.example` aus dem [neuesten Release](https://github.com/praetorianer777/tagebuch/releases/latest) in einen
Ordner legen, dann

```bash
cp env.example .env        # TAGEBUCH_ADMIN_PASSWORD setzen
mkdir -p data && sudo chown 1000 data
docker compose up -d
```

Beim ersten Start laden speaches und Ollama ihre Modelle (zusammen einige GB). Aus dem Quellcode bauen geht mit
`docker compose up -d --build` im Repository; dort lädt `docker compose exec ollama ollama pull qwen3.5:4b` das
Sprachmodell.

Das Handy erlaubt das Mikrofon nur auf HTTPS-Seiten: davor gehört ein Reverse Proxy mit Zertifikat, der
`X-Forwarded-Proto: https` setzt. Danach die Seite im Handy-Browser öffnen und „Zum Startbildschirm hinzufügen“.

| Einstellung | Umgebung | Standard |
|---|---|---|
| Erstes Admin-Konto (nur solange es noch keins gibt) | `TAGEBUCH_ADMIN_USER`, `TAGEBUCH_ADMIN_PASSWORD` | `admin`, – |
| Datenverzeichnis | `TAGEBUCH_DATA_DIR` | `./data` (`/data` im Container) |
| Adresse | `TAGEBUCH_LISTEN_ADDR` | `:8093` |
| Abschreib-Dienst | `TAGEBUCH_STT_URL`, `TAGEBUCH_STT_MODEL`, `TAGEBUCH_STT_KEY`, `TAGEBUCH_STT_LANGUAGE` | `http://localhost:8000`, `deepdml/faster-whisper-large-v3-turbo-ct2`, –, `de` |
| Ollama | `TAGEBUCH_OLLAMA_URL`, `TAGEBUCH_LLM_MODEL` | `http://localhost:11434`, `qwen3.5:4b` |
| Größte Aufnahme (MB) | `TAGEBUCH_MAX_UPLOAD_MB` | `200` |

`STT_CPUS` und `OLLAMA_CPUS` in `.env` begrenzen, wie viele Kerne die beiden Dienste nehmen (Standard 4).

Mit einer Grafikkarte: `ghcr.io/speaches-ai/speaches:latest-cuda` statt `latest-cpu`, `WHISPER__INFERENCE_DEVICE`
auf `cuda`, `WHISPER__COMPUTE_TYPE` auf `float16`, und beiden Diensten die GPU geben.

## Entwicklung

Braucht Go und Node.js.

```bash
TAGEBUCH_ADMIN_PASSWORD=testtest make dev   # API auf :8093, Vite auf :5173
make build                        # Frontend + eine Binärdatei ./tagebuch
make test
```

`eval/` enthält das Testset (30 gesprochene Einträge) und die Skripte, mit denen die Modelle verglichen wurden.
Nur mit Grafikkarte laufen lassen: auf dem Prozessor dauert ein Durchlauf sehr lange und legt den Rechner lahm.
