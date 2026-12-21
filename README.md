# Tagebuch

A spoken diary: record on your phone, the server transcribes and classifies, you confirm.

1. **Record** in the web app (PWA) on the phone. The recording is kept in the browser (IndexedDB) first and
   uploaded as soon as the server can be reached – nothing is lost without a network.
2. **Transcribe** with Whisper through an OpenAI-compatible service (speaches or whisper.cpp locally, or any
   other with `/v1/audio/transcriptions`). The names the author confirmed in earlier entries go along as a hint, so
   that Whisper spells rare names such as “Marie” the way the family does. With a cloud service these names leave
   the server along with the recording.
3. **Classify** with a language model in Ollama or an OpenAI-compatible server such as llama.cpp (default
   `qwen3.5:4b`): title, mood (positive, negative, neutral), whether it concerns the family, and the family
   members mentioned. The relation (“Uroma” → great-grandmother, “Grandpa Joe” → grandfather) comes from a fixed
   word list for German and English, not from the model – the model mixed up generations in `eval/`. Whatever
   the list does not recognise (“Greta”, “the little one”) is set to “unknown”.
   In the same call the model also proposes:
   - **kind**: a *diary* entry about the speaker's present, or a *memory* that recounts the past (childhood
     stories, a grandparent telling about the war);
   - **period**, for memories only: when the recounted events happened, as a GEDCOM date (`1944`, `ABT 1940`,
     `BET 1960 AND 1969`, `FROM 1950 TO 1990`, `BEF 1950`, `MAY 1985`, `12 MAY 1985`), shown in the app as
     “about 1940”, “1960–1969” and so on; empty when the entry names no time;
   - **places** named in the entry (at most five);
   - **topics**, one to three from a fixed list: children, family, work, health, school, travel, celebration,
     home, friends, hobby, history, everyday.

   The schema constrains the period with a regular expression (`pattern`). OpenAI-compatible servers that ignore
   `pattern` may return other date forms; those are dropped and the period stays empty.
4. **Review and confirm**: correct the text, adjust mood, people, kind, period, places and topics, confirm. What
   the model proposed is kept next to the confirmed values, so how often it had to be corrected can be measured
   later. The diary and family views filter by memories, topic and place, and a timeline orders the memories by
   the years they tell about, by decade. With the birth year of the GoTree person an account picked as itself, it
   tells how old the author was; your own timeline also counts your diary entries per year
   (`GET /api/me/years?offset=`).

**Known people.** When you confirm an entry, the app remembers per account who is who: the relation and name of
each person under the lowercased mention (“papa”, “oma gertrud”) and, if a name is set, under the name (“greta”).
The latest confirmation wins; an empty name keeps the one remembered before, and people left at “unknown” are not
remembered. When the next entry of that account is classified, a remembered relation replaces the guess of the
word list and a remembered name fills an empty one, so the review form starts with what you chose before. The
model's own proposal (before the memory) is kept as the suggestion, so the statistics below measure the model,
not the memory. The account page lists the remembered people; remove one that is wrong. “Download my diary”
includes them as `people.json`.

**A page per person.** The people list opens a page for each person: their entries (memories by decade, diary
newest first), the mood of those entries, who, where and which topics come up with them, and what others in the
family shared about them. From there you can tell about them, ask them a question if they have an account, and
correct their name or relation in all your entries at once, also where a group listed them only as a child
(`GET /api/entries?person=&relation=`, `PUT /api/persons`).

**Groups.** A mention of several people (“die Kinder”, “Oma und Opa”, “the kids”) first becomes one person.
“Split into people” on that row (offered on rows without a name) picks who it stands for – known people as buttons, others by name and relation –
and replaces the row by one per person. The new rows keep the mention, so the entry still says how they were
named and the search for “Kinder” finds it; a hint “from “die Kinder”” marks them, and “Undo split” puts the
single row back. Confirming the entry remembers the group under the lowercased mention and its named members as
known people; a split replaces the group remembered before. Where the memory expanded the mention, confirming
counts the group and adds anyone you added to the rows, but taking someone out (“Max wasn't there”) leaves the
remembered group as it was. In the next entries of that account the mention is replaced by the
members, ahead of the person memory, leaving out anyone already named in the entry. The account page lists the
groups under “Known people” to edit or remove; “Download my diary” includes them as `groups.json`. API:
`GET /api/me/groups`, `PUT /api/me/groups/{key}` with `{"members": [{"name", "relation"}]}`,
`DELETE /api/me/groups/{key}`; `PUT /api/entries/{id}` takes the splits as optional
`"groups": [{"mention", "members", "source"}]`, kept on the entry until it is confirmed (left out, they stay;
`"source": "split"` marks a split made in this edit, otherwise a group keeps its source).

**Model accuracy** (account page, admins only): per field – mood, family, kind, period, places, topics, people –
how many confirmed entries carry a suggestion, how many were corrected and the most common correction
(“Mood: 12% corrected (5 of 41) · most often Neutral → Positive”). It counts the confirmed entries of all
accounts, but shows only numbers and fixed values such as moods and relations – no text, names or places. A field
counts only entries classified after the model was first asked for it (people: from this version on). Also as
JSON: `GET /api/stats/corrections?since=YYYY-MM-DD`.

**Search.** The search field of the diary finds entries in which every typed word starts a word of the text,
title, people or places, regardless of case and accents (“jurgen umgez” finds “Jürgen … umgezogen”). The results
show the passage around the matches. It uses SQLite's FTS5 index, kept up to date by triggers.

**Date.** An entry is dated by when it was recorded; “Change date” moves it to the day it is about, keeping the
recording time (`spokenAt`). Words in the text that name one day – “gestern”, “vorgestern”, “letzten Freitag”,
“am Sonntag”, “am 3. Dezember”, “am 3.12.”, “yesterday”, “last Friday”, “December 3” – are found by a fixed list
(no model), counted from the recording, and offered as the date; vague words such as “neulich” or “letzte Woche”
are not. `PUT /api/entries/{id}` takes `"recordedAt"` (RFC 3339).

**Photos.** With Immich set up, the entry page links photos from your own Immich library: from the day of a diary
entry, from the years of a memory, of the people named in it (by the names Immich's face recognition knows), or by
a search for what is in them. The photos stay in Immich; Tagebuch keeps their ids and fetches the images with the
author's key, so people an entry is shared with see its photos without an Immich account. “Note in Immich” adds
the entry's title and date to the photos' descriptions in Immich, after what is there.

**Prompts and this day.** When nothing comes to mind, the recorder suggests a question to tell about: general ones
and ones about the people you confirmed (“How did you meet Marie?”). An answered question is kept with the entry
(`prompt`), shown on it, and handed to the model with the text. Answered questions are not suggested again until
all are answered; then the one answered longest ago comes first (`GET /api/me/prompts`). Below the recorder are your entries from the same
calendar day in earlier years (`GET /api/entries/on-this-day?day=MM-DD&year=YYYY&offset=minutes`).

**Questions from the family.** Under Family → Questions everyone can ask another account to tell about something
(“How did you two meet?”). The recipient sees the question above the suggestion on the recorder, answers it by
recording, or declines it. The answer is an ordinary entry that keeps the question and who asked it; the asker
can read it once it is shared and confirmed, and learns nothing about answers that stay private. Withdrawing a
question keeps the entries that answer it (`GET /api/members`, `GET/POST /api/questions`,
`DELETE /api/questions/{id}`, `PUT /api/questions/{id}/declined`; the upload takes a `question` field). Devices
with the daily reminder on also get a notification for each new question; it opens the recorder with the question.

**Noticed.** Above the weekly review the server points out up to three patterns it counted in your confirmed
entries, one per kind: decades between your memories you have not told about yet (with a question to start), people
or topics clearly more positive or negative than your entries overall, a change of mood over the last 30 days,
someone often named in diary entries who has not come up for six weeks (memories do not count), a weekday that is
more positive or negative, and the time of day you mostly record. Each needs enough entries before it is shown
(at least six in the group, and a clear difference). A hint can be hidden, the “not mentioned” kind turned off,
and hidden hints shown again (`GET /api/me/patterns?offset=minutes`, `POST/DELETE /api/me/patterns/dismissed`).

**Review.** The diary's “Review” tab shows:
- **Weekly review**: every Monday the language model sums up the week before, from your confirmed entries,
  in a few sentences. The worker writes it when no recording is waiting. A review can be written again, and the
  current week can be summed up so far. It is only for you.
- **Mood over time**: the moods of your entries per week (3 months) or per month (12 months).
- **Moods by topic and by person**: e.g. that work entries were mostly negative and the ones about Jürgen mostly
  positive.

API: `GET /api/me/reviews`, `POST /api/me/reviews/{monday}`, `GET /api/me/moods?from=YYYY-MM-DD&to=YYYY-MM-DD&offset=minutes`.

**GoTree.** Confirmed family entries can be sent to [GoTree](https://github.com/praetorianer777/GoTree), the
family tree app, as stories linked to the people they are about, with the recording and its transcript. Sending is
manual, from the entry, and only its author can do it; see “Sending entries to GoTree” below and
[docs/gotree-bridge.md](docs/gotree-bridge.md).

Several people: everyone has their own account and diary. Entries are private – admins do not see them either –
and can be shared with the family one by one; confirmed shared entries of all accounts appear under “Family”.
An admin creates the accounts in the app (⚙ top right). The “People” tab of the diary and family views lists
everyone mentioned, with a link to all entries about them – say, every entry where great-grandma Gertrud appears.

The interface is in English and German; the language can be switched on the login page and in the account
settings. Under the hood everything is English – stored values, the classification prompt, the Markdown files –
and only the interface translates it. Entries can be spoken in any language Whisper and the model understand.

Only one entry is processed at a time, so a server without a graphics card stays usable.

## Data

Everything lives in the data directory:

- `tagebuch.db` – SQLite, the app's index, including the reminder subscriptions and the push key pair
- `journal/<account>/<year>/<date>_<time>_<random>.webm` – the recording
- `journal/<account>/<year>/<date>_<time>_<random>.md` – confirmed entries as Markdown with YAML front matter
  (author, mood, family, shared, kind, period, places, topics, people with relation), readable without this app

The mood values (`positive`, `negative`, `informative` – shown as “Neutral”) are the same as for stories in GoTree, so a later
hand-over needs no conversion.

## Backup

- **Download my diary** (account page, everyone): a ZIP of your own entries – each recording with a Markdown
  file (also for entries not confirmed yet) and `entries.json` with all fields. Entries others shared with you
  are not included; they belong to their authors.
- **Full backup** (account page, admins only): a ZIP with a consistent copy of `tagebuch.db` and the whole
  `journal/` folder of all accounts, laid out like the data directory.
- The same full backup from the command line, also while the server runs:
  `docker compose exec tagebuch tagebuch backup /data/backup.zip` (outside Docker: `tagebuch backup file.zip`
  with the same `TAGEBUCH_DATA_DIR`). Move the file out of `data/` afterwards.

To restore a full backup: `docker compose stop tagebuch`, empty `data/` (including `tagebuch.db-wal` and
`tagebuch.db-shm`), unpack the ZIP into it, `sudo chown -R 1000 data`, then `docker compose start tagebuch`.

## Running it

With the published image (`ghcr.io/praetorianer777/tagebuch`, amd64 and arm64): put `docker-compose.yml` and
`env.example` from the [latest release](https://github.com/praetorianer777/tagebuch/releases/latest) into a
folder, then

```bash
cp env.example .env        # set TAGEBUCH_ADMIN_PASSWORD
mkdir -p data && sudo chown 1000 data
docker compose up -d
```

On the first start speaches and Ollama download their models (several GB together). To build from source, run
`docker compose up -d --build` in the repository (with `COMPOSE_PROFILES=stt,llm` in `.env`); there,
`docker compose exec ollama ollama pull qwen3.5:4b` fetches the language model.

Passwords are changed in the app (⚙); admins can set a new one for any account there. If the only admin is
locked out:

```bash
docker compose exec tagebuch tagebuch reset-password <username>
```

prints a new random password for that account and logs out all its devices.

Password checks are limited: five tries per account, then one every 20 seconds (a right password gives its try
back), and 20 a second for all accounts together; beyond that the login and the password change answer 429. The
limits live in memory and start over when the server restarts.

**HTTPS:** phones only allow the microphone on HTTPS pages. Three ways to get there:

- The bundled Caddy, for a domain that points at the server with ports 80 and 443 open to the internet: in
  `.env` add `https` to `COMPOSE_PROFILES` and set `TAGEBUCH_DOMAIN=tagebuch.example.org`. Caddy fetches the
  certificate from Let's Encrypt and keeps it in the `caddy-data` volume. `TAGEBUCH_PORT=127.0.0.1:8093` keeps
  the plain HTTP port off the network.
- Your own reverse proxy (nginx, Traefik, …) in front of port 8093. It must pass on `Host` and set
  `X-Forwarded-Proto: https`, otherwise the login cookie is not marked Secure. Recordings can be large: allow
  request bodies up to `TAGEBUCH_MAX_UPLOAD_MB` (nginx: `client_max_body_size 200m;`).
- Without a public domain, through [Tailscale](https://tailscale.com): with MagicDNS and HTTPS enabled for the
  tailnet, `tailscale serve --bg 8093` on the server makes the app available at
  `https://<machine>.<tailnet>.ts.net` to every device in the tailnet, including the phone with the Tailscale
  app. `tailscale serve reset` stops it.

Then open the page in the phone's browser and “Add to Home Screen”.

**Daily reminder:** in the account settings everyone can turn on a notification per device at one or two times of
their choice. With one time it is skipped on days something was already recorded, with two times when something was
recorded in the four hours before. It is a Web Push notification, so it needs HTTPS as
well, and the server must be able to reach the browsers' push services (Google, Mozilla, Apple) on the internet.
iPhones and iPads (iOS 16.4 or newer) only allow it for the app added to the home screen and opened from there,
not in Safari itself. The server creates its push key pair (VAPID) on the first start and keeps it in
`tagebuch.db`; if the database is replaced by one without it, every device has to turn the reminder on again.

**Your own services instead of the bundled ones:** set the address in `.env` and remove the service from
`COMPOSE_PROFILES`. Admins can also override address, model, language and keys in the app (⚙ → Admin → Services) and
test the connection there; those settings win over `.env`, an empty field goes back to the `.env` value.
API keys are never shown again once saved. With Ollama, the page also shows whether the model is on the server and
can download it there, so `ollama pull` is not needed.

- Transcription: any service with an OpenAI-compatible `/v1/audio/transcriptions` – your own speaches or
  whisper.cpp server, or OpenAI itself:
  ```
  COMPOSE_PROFILES=llm
  TAGEBUCH_STT_URL=https://api.openai.com
  TAGEBUCH_STT_MODEL=whisper-1
  TAGEBUCH_STT_KEY=sk-…
  ```
  whisper.cpp: `whisper-server -m ggml-large-v3-turbo.bin --host 0.0.0.0 --port 8771
  --inference-path /v1/audio/transcriptions --convert` (`--convert` needs ffmpeg and turns the phone's WebM into
  WAV).
- Classification: your own Ollama (`TAGEBUCH_LLM_URL=http://…:11434`, pull the model there with
  `ollama pull qwen3.5:4b`) or any OpenAI-compatible server with JSON schema support, such as llama.cpp:
  ```
  COMPOSE_PROFILES=stt
  TAGEBUCH_LLM_API=openai
  TAGEBUCH_LLM_URL=http://llama-host:8080
  ```
  with `llama-server -m Qwen3.5-4B-Q4_K_M.gguf --jinja --host 0.0.0.0 --port 8080`. The app switches the model's
  thinking off per request (`chat_template_kwargs`), which llama-server only passes on with `--jinja`. With
  `TAGEBUCH_LLM_KEY` a service with a key works too.

| Setting | Environment | Default |
|---|---|---|
| First admin account (only while there is none) | `TAGEBUCH_ADMIN_USER`, `TAGEBUCH_ADMIN_PASSWORD` | `admin`, – |
| Data directory | `TAGEBUCH_DATA_DIR` | `./data` (`/data` in the container) |
| Address | `TAGEBUCH_LISTEN_ADDR` | `:8093` |
| Transcription | `TAGEBUCH_STT_URL`, `TAGEBUCH_STT_MODEL`, `TAGEBUCH_STT_KEY`, `TAGEBUCH_STT_LANGUAGE` | `http://localhost:8000`, `deepdml/faster-whisper-large-v3-turbo-ct2`, –, detected |
| Language model (`ollama` or `openai`-compatible) | `TAGEBUCH_LLM_API`, `TAGEBUCH_LLM_URL`, `TAGEBUCH_LLM_MODEL`, `TAGEBUCH_LLM_KEY` | `ollama`, `http://localhost:11434`, `qwen3.5:4b`, – |
| Largest recording (MB) | `TAGEBUCH_MAX_UPLOAD_MB` | `200` |
| GoTree address and API token (role `edit`) | `TAGEBUCH_GOTREE_URL`, `TAGEBUCH_GOTREE_TOKEN` | –, – (off) |
| Immich address | `TAGEBUCH_IMMICH_URL` | – (off) |

Setting `TAGEBUCH_STT_LANGUAGE` (`de`, `en`, …) when everyone speaks the same language avoids Whisper guessing
wrong on short recordings. Do not give whisper-server a fixed `--prompt`: Tagebuch sends each author's names with
the recording, and a server-wide prompt would also bias other clients such as a voice assistant.

`COMPOSE_PROFILES` (`stt`, `llm`, `https`) selects the bundled services. `STT_CPUS` and `OLLAMA_CPUS` in `.env` limit how
many cores the two services take (default 4).

With a graphics card: `ghcr.io/speaches-ai/speaches:latest-cuda` instead of `latest-cpu`,
`WHISPER__INFERENCE_DEVICE` set to `cuda`, `WHISPER__COMPUTE_TYPE` to `float16`, and give both services the GPU.

### Sending entries to GoTree

1. GoTree needs a version that takes stories by external id, i.e. a version after 0.1.0.
2. In GoTree, under **Settings → API tokens**, create a token (named e.g. “Tagebuch”; every change Tagebuch makes
   shows under that name in GoTree's change log). Either take the preset **edit**, or give it only what Tagebuch
   needs:

   | Permission | Why |
   |---|---|
   | `stories:write` | create and replace the stories |
   | `media:write` | upload the recordings |
   | `persons:read` | find the people mentioned |
   | `tree:read` | resolve relations such as “Oma” from your place in the tree |
   | private | ask how two people are related, which GoTree treats as private |
   | own content only | optional; the token then changes only the stories and recordings it made |

   GoTree's preset “Companion app: stories and recordings” lacks `tree:read` and private. A read token is not
   enough.
3. In Tagebuch, an admin enters GoTree's address and the token under ⚙ → Admin → Services → GoTree (or sets
   `TAGEBUCH_GOTREE_URL` and `TAGEBUCH_GOTREE_TOKEN`) and presses “Test connection”: it reports an unreachable
   server, a wrong or read-only token, the permissions a token lacks and a GoTree that is too old. The check
   changes nothing in GoTree. The token is never shown again or logged.
4. Each account picks who it is in the tree under ⚙ → People. That person becomes the stories' author, and
   relations in the entries (“Oma”) are taken from them.
5. On a confirmed family entry, “Send to GoTree” shows the story and, for each person in the entry, the people in
   the tree who fit; pick or leave out, then send. Sending again replaces the story. The diary filter “Not yet in
   GoTree” lists the family entries that were never sent or changed since.

Unshared entries become private stories in GoTree, which every editor of the tree can read; shared ones become
family stories. Nothing is ever created among GoTree's people, and deleting an entry in Tagebuch keeps its story
in GoTree.

### Photos from Immich

1. An admin enters Immich's address under ⚙ → Admin → Services → Immich (or sets `TAGEBUCH_IMMICH_URL`) and
   presses “Test connection”. Immich 1.120 or later.
2. Everyone who wants to link photos creates an API key in Immich under **Account settings → API keys** and enters
   it under ⚙ → Me → Photos from Immich. Each account sees only its own library. The key is checked when saved,
   kept on the server and never shown again.

   | Permission | Why |
   |---|---|
   | `asset.read` | search the photos and check that a linked photo is yours |
   | `asset.view` | show the photos |
   | `person.read` | find the photos of the people in an entry |
   | `user.read` | show whose library is connected |
   | `asset.update` | optional; only for “Note in Immich” |

Removing the key under ⚙ → Me keeps the links, but the photos are not shown until a key is entered again.

## Testing on a phone

`scripts/dev-phone.sh` makes a diary running on your machine (port 8093, e.g. from `scripts/dev-local.sh`)
reachable from a phone over HTTPS with `tailscale serve`, or explains the alternatives when Tailscale is
missing. Then, on an iPhone (Safari) and an Android phone (Chrome):

- [ ] Log in, record about 30 seconds with a pause in between, stop: “Saved”, and the entry reaches review
      with a sensible transcript. The level ring moves while recording.
- [ ] Play the recording back on the entry page.
- [ ] Upload an existing recording (iPhone: a Voice Memo, `.m4a`).
- [ ] Offline queue: switch on airplane mode, record, stop – “Saved on the phone”. Switch airplane mode off: the
      recording is uploaded by itself (or with “Send now”); also once with the app closed in between.
- [ ] Add to Home Screen (iPhone: Share → “Add to Home Screen”; Android: menu → “Install app”), start it from
      there: it opens without browser bars and the microphone works. On the iPhone the home screen app keeps
      its own login and waiting recordings, separate from Safari.
- [ ] Deny the microphone once: the app explains how to allow it.
- [ ] Lock the screen during a recording and unlock again: note whether the recording goes on, stops with what
      was recorded so far, or is lost – phones may cut the microphone off in the background.

## Development

Needs Go and Node.js.

```bash
TAGEBUCH_ADMIN_PASSWORD=testtest make dev   # API on :8093, Vite on :5173
make build                                  # frontend + a single binary ./tagebuch
make test
```

Interface texts live in `web/src/i18n/` (`en.ts` defines the keys, `de.ts` must provide all of them).

`eval/` holds the test set (30 spoken German entries) and the scripts the models were compared with. Only run it
with a graphics card: on the CPU a run takes very long and makes the machine unusable.
