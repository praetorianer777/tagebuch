# Changelog

## [Unreleased]

## [0.2.1] - 2026-12-11

### Added

- `tagebuch reset-password <username>` gives an account a new random password from the server's command line,
  for an admin who is locked out (`docker compose exec tagebuch tagebuch reset-password <username>`).
- `tagebuch version` prints the version.

### Added

- Admins can change the transcription and language model services in the app (⚙ → Services): address, model,
  language and API key, each overriding the value from the environment until reset, with a button to test the
  connection. Changes apply to the next entry without a restart.
- The interface is available in English and German and starts in English; the language can be switched on the
  login page and in the account settings.
- Entries in English are understood too: the classification prompt is English for every entry (the title stays
  in the entry's language), and the word list recognises English kinship words (“my dad”, “Grandpa Joe”,
  “great-grandma Rose”).
- Classification also works with OpenAI-compatible servers such as llama.cpp (`llama-server`), vLLM or LM
  Studio: `TAGEBUCH_LLM_API=openai` and `TAGEBUCH_LLM_URL`, with `TAGEBUCH_LLM_KEY` if needed.
- Bundled services can be switched off with `COMPOSE_PROFILES` when you use your own Whisper or language model
  server.

### Changed

- Relations are stored in English (`grandmother` instead of `grossmutter`); existing entries are converted on
  the first start. Female and male cousins are now one relation, “cousin”.
- Markdown files of confirmed entries use English keys (`mood`, `family`, `persons`, …). Files written before
  keep their German keys until the entry is saved again.
- Whisper detects the language of each recording unless `TAGEBUCH_STT_LANGUAGE` is set; it used to default to
  German.
- `TAGEBUCH_OLLAMA_URL` is now `TAGEBUCH_LLM_URL`; the old name still works.
- Addresses inside the app are English (`/review`, `/journal`, `/family`, `/account`).
- README and changelog are in English.

### Fixed

- The compose file takes address, model, key and language for transcription and the language model from `.env`;
  before, the bundled services were hard-wired.

## [0.1.0] - 2026-12-11

### Added

- Recording on the phone as a PWA, also offline: recordings wait in the browser and are uploaded as soon as the
  server can be reached.
- Transcription with Whisper through an OpenAI-compatible service (speaches, whisper.cpp).
- Classification with Ollama (`qwen3.5:4b`): title, mood (positive, negative, informative), whether it concerns
  the family, family members mentioned; a fixed word list determines the relation.
- Review and confirm; confirmed entries are also written as a Markdown file next to the recording.
- Several accounts: every diary is private, single entries can be shared with the family. An admin creates the
  accounts.
- Docker image for amd64 and arm64 at `ghcr.io/praetorianer777/tagebuch`, plus a compose file with speaches and
  Ollama.
