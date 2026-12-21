# Changelog

## [Unreleased]

## [0.16.0] - 2026-12-21

### Added

- The daily reminder can have a second time, for example one in the morning and one in the evening. With two times,
  a recording in the morning does not cancel the evening's reminder, and the morning has its own text.

### Fixed

- A reminder also makes itself noticed when an earlier one is still showing on the phone, instead of silently
  replacing it.

## [0.15.2] - 2026-12-20

### Fixed

- Logging out works without a connection to the server too. The app forgets the account at once, and the server
  ends the session the next time it can be reached.

- The offline notice says why the server counts as unreachable (an answer such as 403, no answer, or no
  connection), has a button to try again, and disappears as soon as the server answers again.

## [0.15.1] - 2026-12-17

### Fixed

- Admins find their own Immich API key right below the Immich address in the services settings, not only on the
  “Me” tab, and the field appears as soon as the address is saved.

## [0.15.0] - 2026-12-17

### Changed

- On a large screen the app uses the width of the window: the main navigation sits in the header, the journal
  shows its filters in a column on the left and the entries in two columns, a person's page keeps the summary next
  to the entries, the timeline puts each decade beside its memories, and the people list, questions and review
  are laid out side by side. Phones look as before.

- Badges on entries (mood, family, topic) are a little larger.

### Fixed

- The journal no longer ends after the newest 500 entries: older entries load by themselves while you scroll down.

- A person's page and the timeline count and show all entries, also beyond 500, so the number of entries, the
  moods and “often together with” match the people list.

- The tabs under the header no longer show a small scrollbar on the desktop, and the journal filters wrap onto a
  second line where there is room instead of scrolling sideways.

- The moods on a person's page are always in the order positive, neutral, negative.

- “Neutral” in the mood charts is darker in the light theme and lighter in the dark theme, so it stands out from
  the background (3:1), and “Correct name or relation” is as easy to tap as other controls.

## [0.14.1] - 2026-12-16

### Fixed

- Correcting a person on their page now also changes them in the remembered groups (such as “die Kinder”) and in
  the journal files next to the recordings, and changes exactly the entries the page shows.

- Going from one person's page to another no longer keeps the first person's name in the correction form, where
  applying it would have renamed the wrong person.

### Security

- Password guessing is limited per account and overall, also when many tries arrive at once, and the password
  change is limited the same way. Too many tries get “try again in … seconds” instead of a long wait for everyone.

- Photos of entries are no longer kept in the browser cache, so they cannot be seen on a shared device after
  logging out or after the entry stops being shared.

- A failed upload no longer shows the server's internal error message.

## [0.14.0] - 2026-12-16

### Added

- Every person in the people list has a page: all entries with them, the mood of those entries, who, where and
  which topics often come up with them, and what the family shared about them. From there you can record a story
  about them, ask them a question, or correct their name or relation in all your entries at once.

### Changed

- The Docker image is built on Alpine 3.24.

## [0.13.0] - 2026-12-16

### Added

- A phone with the daily reminder on is also notified when someone in the family asks you a question, and the
  notification opens the recorder to answer it. Phones that had the reminder on before show the notification
  titled “Tagebuch” until the reminder is saved again (change its time, or turn it off and on).

- The timeline tells how old you were in each memory and in each decade, and in the family timeline how old the
  author was. The birth year comes from the person you picked as yourself in GoTree. Your own timeline also shows
  how many diary entries you recorded each year.

## [0.12.0] - 2026-12-16

### Added

- The review tab points out patterns in your entries: decades you have not told about yet, people and topics that
  are clearly more positive or negative, a change of mood, someone who has not come up for weeks, weekdays and the
  time of day you record. Hints can be hidden, and the “not mentioned for weeks” kind turned off.

### Fixed

- Someone known as a son or daughter no longer shows up a second time as “child” after being named in a group
  such as “die Kinder”, and the group no longer makes the app forget that they are a son or daughter. People
  already listed twice are shown once.

## [0.11.0] - 2026-12-16

### Added

- A timeline next to the entries and people shows your memories, or those the family shared, in the order of the
  years they tell about, grouped by decade.

- Ask someone in the family a question under Family → Questions. They see it on the recorder and answer it by
  recording, or decline it. You can read the answer once they share it with the family.

## [0.10.0] - 2026-12-15

### Changed

- Story prompts you have answered are not suggested again until you have answered all of them; then the one you
  answered longest ago comes back first.

## [0.9.1] - 2026-12-15

### Fixed

- Correcting a person's name or relation in an already confirmed entry now also corrects what the app remembers
  about them, so a slip such as a wrong name no longer comes back in suggestions and story prompts.

## [0.9.0] - 2026-12-15

### Added

- The date of an entry can be changed afterwards (“Change date” under the title), for when you tell about it a day
  later. If the text says when it happened – “gestern”, “letzten Freitag”, “am 3. Dezember”, “yesterday” – the
  entry offers that day. The recording time stays visible.
- Photos from Immich: link photos from your own Immich library to an entry – from the same day, from the years
  of a memory, of the people in it, or by searching for what is in them. People you share the entry with see the
  photos too. “Note in Immich” writes the entry's title and date into the photos' descriptions in Immich. An admin
  sets Immich's address; everyone connects their own library with an API key under ⚙ → Me.
- Full-text search: every word you type has to occur, as the start of a word, in the text, title, people or places,
  regardless of case and accents (“jurgen” finds “Jürgen”). The results show the passage around the matched words
  with them highlighted.
- “Today one year ago”: below the recorder you see your entries from the same day in earlier years.
- A “Review” tab in the diary: a weekly review that the language model writes every Monday from your confirmed
  entries of the week before (also on request for the current week), your mood over the last 3 or 12 months, and
  moods by topic and by person.
- Story prompts: when you do not know what to tell, the recorder suggests a question – general ones (“What was
  your first day at school like?”) and ones about the people you confirmed (“How did you meet Marie?”). Answer it,
  and the question is kept with the entry and helps to classify it.

### Changed

- On a large screen an entry uses the width: the recording, title and text on the left, kind, mood, people, places
  and topics on the right.

### Fixed

- The fields of a person in an entry are labelled with what belongs in them: the mention as said in the text, the
  name of who it is, and the relation to you. The browser no longer offers to fill them with your own name, which
  could put a surname where the person's name belongs.
- Suggested titles come in the language of the entry: German entries no longer get English titles from smaller
  models.
- The recording sent to GoTree carries your corrected text as its transcript instead of what transcription first
  heard, so misheard names no longer turn up there. Sending an entry again updates it.

## [0.8.0] - 2026-12-15

### Changed

- The settings page is split into tabs: “Me” (language, app, reminder, password), “People” (known people and who
  you are in GoTree), “Data” (backup) and, for admins, “Admin” (accounts, services, model accuracy).
- Each service under Admin → Services is a collapsed row showing the address it uses, and has its own Save button
  next to its connection test.

### Fixed

- A GoTree token with chosen permissions, such as GoTree's companion app preset, is no longer reported as
  read-only. The connection test and sending name the permissions the token lacks, and the README lists the
  ones Tagebuch needs.

## [0.7.2] - 2026-12-14

### Security

- Recordings are no longer kept in the browser's cache. On a phone or computer shared by several accounts, the
  next person could otherwise play a private recording for up to a day after the owner logged out, and a recording
  stayed playable for a day after its entry stopped being shared.

- Reminders can no longer be used to make the server send requests into its own network. Any account could register
  a push address whose name pointed to a local service, or that redirected there; pushes now only go to public
  addresses and follow no redirects.

## [0.7.1] - 2026-12-14

### Added

- Transcription gets the names the author confirmed in earlier entries as a hint, so that rare names such as
  “Marie” are recognised and spelled the way the family spells them. Each account sends its own names.

### Changed

- Recordings are made without the phone's call filters for echo and noise. They clipped word endings and quiet
  consonants, so Whisper only got fast speech right when it was slow and clear; Whisper copes with background
  noise on its own.

- The mood “Informative” is now called “Neutral”, and the language model is told that an ordinary day without a
  clear feeling belongs there. With mixed feelings it picks the one that weighs more. Entries keep their mood;
  exports and GoTree still use the value `informative`.

## [0.7.0] - 2026-12-13

### Added

- Confirmed family entries can be sent to GoTree, the family tree app, as stories with their recording and
  transcript. An admin sets GoTree's address and an API token with access “edit” under ⚙ → Services → GoTree (or
  with `TAGEBUCH_GOTREE_URL` and `TAGEBUCH_GOTREE_TOKEN`); “Test connection” says whether GoTree answers and
  whether the token is wrong or may only read. GoTree needs a version after 0.1.0.

- Under ⚙ → GoTree each account searches the family tree and picks who it is there. That person becomes the
  author of the stories it sends, and relations such as “Oma” are looked up from them.

- “Send to GoTree” on a confirmed family entry first shows the story and, for each person in the entry, who in the
  tree fits name and relation; one match is chosen for you, otherwise you pick someone or leave the person out.
  Your choices are remembered for the next entries. Sending again replaces the story; links added in GoTree stay,
  and if the story was edited in GoTree since, you are asked before it is overwritten. Unshared entries become
  stories only GoTree's editors can read. A recording too large for GoTree is left out and the entry says so.

- Entries sent to GoTree are marked “In GoTree”, or “Changed since sent” once you edit them, and the diary filter
  “Not yet in GoTree” lists the family entries still to send.

## [0.6.1] - 2026-12-13

### Added

- The account page and the login show the Tagebuch version, and the server's version too when the installed app
  is an older build than the server.

### Fixed

- The installed app also opens offline when a reverse proxy refuses access from outside the home network (403)
  instead of showing only “The server cannot be reached”.

- The installed app no longer stays blank when the server does not answer at all, for example when it is reached
  at a home address over mobile data. The recorder opens at once for the account last used on the phone, and after
  a few seconds without an answer the offline notice appears; recordings wait on the phone as before.

- A recording that is still running when the app switches to the login, because the session has ended, is kept
  on the phone and uploaded after the next login instead of being lost.

## [0.6.0] - 2026-12-13

### Added

- Mentions of several people at once, such as “die Kinder” or “Oma und Opa”, can be split into the people they
  stand for on the review page: pick known people or add others with name and relation. The new rows show which
  mention they came from, and “Undo split” puts it back. Once you confirm the entry, the next entries list these
  people instead of the mention. The account page shows the remembered groups under “Known people”, to edit or
  remove. “Download my diary” includes them as `groups.json`.

## [0.5.0] - 2026-12-12

### Added

- The app remembers who is who: when you confirm an entry, the relation and name you chose for each person are
  kept for your account, and the next entries mentioning “Papa” or “Greta” start with them instead of “unknown”.
  The account page lists these “Known people”; remove one that is wrong. “Download my diary” includes them as
  `people.json`.
- Admins see on the account page how often the language model's suggestions were corrected (“Model accuracy”),
  per field with the most common correction, optionally from a start date. It counts the confirmed entries of
  all accounts but shows only numbers, nothing of their content.

## [0.4.0] - 2026-12-12

### Added

- The language model now also tells diary entries from memories of the past, and for memories proposes when
  the recounted events happened (“about 1940”, “1960–1969”). It also lists the places an entry names and picks
  up to three topics such as family, travel or history.
- The review page has a Diary/Memory switch, a field for the time a memory is about with a readable preview,
  places to add and remove, and topic buttons; where you changed the model's proposal, it is shown as a
  suggestion. Places of confirmed entries lead to all entries naming them.
- Cards mark memories with their time (“Memory · about 1940”) and show up to two topics.
- The diary and family views filter by memories, by topic and by place; the search also finds places.
- Kind, period, places and topics are part of the Markdown files and of `entries.json` in “Download my diary”.
  Markdown files of confirmed entries are rewritten once on the next server start to include them.
- The review page has a button to try all failed entries again at once.

### Changed

- When the language model is not downloaded yet, or the address or key of a service is wrong, new entries now
  wait and are processed by themselves once that is fixed, instead of each one failing.

## [0.3.0] - 2026-12-11

### Added

- `tagebuch reset-password <username>` gives an account a new random password from the server's command line,
  for an admin who is locked out (`docker compose exec tagebuch tagebuch reset-password <username>`).
- `tagebuch version` prints the version.
- HTTPS without your own reverse proxy: add `https` to `COMPOSE_PROFILES` and set `TAGEBUCH_DOMAIN`, and the
  bundled Caddy fetches a Let's Encrypt certificate. The README also explains HTTPS through your own proxy or
  `tailscale serve`, and has a checklist for testing on iPhone and Android.
- “Download my diary” on the account page: a ZIP of your own entries with recordings, Markdown files and all
  fields in `entries.json`.
- Admins can download a full backup (database and all recordings) on the account page, or write one from the
  command line with `tagebuch backup <file.zip>`, also while the server runs.
- A “People” tab in the diary and family views lists everyone mentioned, how often and when last; a name leads
  to all entries about that person, and the people on an entry link there too.
- Admins can download the Ollama language model from ⚙ → Services, with a progress bar; the page shows whether
  the model is on the server. The download goes on when the phone locks its screen.
- Optional daily reminder: a notification on each device at a time of your choice, skipped on days you already
  recorded something. It needs HTTPS; on iPhone and iPad it works in the app added to the home screen.
- An “Install app” button on the account page and a small, dismissible hint on the record page put Tagebuch
  on the home screen; on iPhone and iPad they explain Share → “Add to Home Screen”. Both stay hidden in the
  installed app.

### Changed

- Error messages from the server are shown in the interface language.
- Markdown files of entries confirmed before 0.2.0 are rewritten once with English keys on the next server
  start, so all files share one format.
- Refreshed look: calm blue tones, line icons in the bottom bar with a highlighted current page, a top
  bar with your initial leading to the account, and calmer cards.
- Easier to read and to tap: higher contrast for grey text, above all in dark mode, buttons and links at least
  44 px tall, 16 px text in all input fields (no zooming on iPhone), a visible focus ring for keyboard users and
  a narrower text column on wide screens.

### Fixed

- Voice memos and other M4A recordings from iPhones were rejected as an unsupported format.
- The microphone no longer stays on when the browser cannot record, and the level meter moves on Safari.
- The installed app can record without a network: it opens for the account last logged in on the phone, shows
  that it is offline, and uploads the recordings once the server is back. Before, it only showed that the server
  could not be reached.

## [0.2.0] - 2026-12-11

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
