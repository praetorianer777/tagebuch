# Handing family entries over to GoTree

Confirmed family entries should end up in [GoTree](https://github.com/praetorianer777/GoTree), the family tree
app, as stories linked to the people they are about, so descendants can browse them with the voice that told
them. This document records what GoTree offers today, how the hand-over is meant to work, and what Tagebuch needs
from GoTree for it. `internal/gotree` holds the first, pure part of it: the payload and the relation check. Nothing
is wired into the API, the UI or the worker yet.

State of GoTree as read on 2026-12-11 (main at `1479208`, branches `feat/55-stories` and `feat/57-api-tokens`).

## What GoTree offers today

| Need | GoTree | State |
|---|---|---|
| Stories | `stories` table (migration 10) and `GET/POST /api/stories`, `GET/PUT/DELETE /api/stories/{id}` | Done on `feat/55-stories` (commit `1658218`), **not merged into main**; issue #55 still open |
| Story fields | `title` (≤200 chars, required), `text` (Markdown, ≤200 000), `date` (GEDCOM date), `placeId`, `kind` (`diary`, `memory`, `anecdote`, `other`), `mood` (`positive`, `negative`, `informative`, empty), `authorId` (a person), `privacy` (`private`, `family`), `links` (persons, families, events) | Same branch. Mood values match Tagebuch's |
| Privacy | `private`: only users who may edit the tree see the story and its media; `family`: also viewers and share links (when those show everyone the story is about in full) | Same branch |
| Recordings | `POST /api/media?entityType=story&entityId=N` (multipart, part `file`), accepts WebM/Opus, MP3, M4A, OGG, WAV; `PUT /api/media/{id}` sets `title`, `date`, `description`, `transcript` | Upload exists on main; `story` as link target on the stories branch |
| Idempotent upload | Media are kept once per file content (SHA-256) per tree; uploading the same file again returns the existing medium (200 instead of 201) and the link insert is `ON CONFLICT DO NOTHING` | Main |
| Person search | `GET /api/persons?q=` matches the start of any name word, ignores case and diacritics, covers alternate names and nicknames; `limit` ≤ 500 | Main |
| Relationship | `GET /api/relationship?a=&b=` says what `b` is to `a`: `kind` (`self`, `blood`, `spouse`, `spouse_of_relative`, `relative_of_spouse`, `none`) and `kinship` (`up` generations from `a` to the common ancestors, `down` to `b`, `half`, `adoptive`) | Main |
| Relatives around a person | `GET /api/tree/{id}?up=&down=&siblings=1` returns the persons and families around a person | Main |
| Person sex | `M`, `F`, `U` (unknown), `X` | Main |
| Auth | Only the browser session cookie (`POST /api/auth/login`). Requests without a browser pass the cross-origin check; viewers may only `GET` | Main |
| API tokens | `api_tokens` table (bound to one user and one tree, role `read` or `edit` capped by the user's role, hash only, expiry, last use, revocation), `change_log.token_name` | **In progress, uncommitted** in the `feat/57-api-tokens` worktree; issue #57 open |
| External ids | None. Stories have `gedcom_xref` for GEDCOM round trips but no field a companion app could own | Missing |
| Account ↔ person | GoTree users are not linked to a person in the tree | Missing (and not needed, see below) |
| Timed transcripts, speaker | Media have one plain `transcript` | Planned in #56 |
| OpenAPI description | None | Planned in #57 |

## Which entries go over

An entry is handed over when it is **confirmed** and marked **family** (`gotree.Eligible`). The `shared` flag
decides GoTree's privacy: shared entries become `family` stories, the others `private` ones.

`private` in GoTree is not the same as private in Tagebuch: every editor of the tree can read a private story,
while a Tagebuch entry that is not shared is seen by its author only, admins included. Sending is therefore
the author's decision (see the next section), and the button for an unshared entry says that GoTree's editors
will see it.

## Manual or automatic

Proposed: **manual first**. A "Send to GoTree" button on a confirmed family entry, shown only to its author and
only when GoTree is configured and the author's account is linked to a person (see below). It shows which
people were found in the tree and lets the author pick the right one where the match was unclear, then sends.

Later, a per-account option "send family entries to GoTree when I confirm them" can run the same steps in the
worker after confirmation. Unclear matches are then left out of the links and the entry is marked so the author
can fix them in Tagebuch or in GoTree.

Tagebuch remembers per entry: the GoTree story id, the medium id of the recording, the time it was sent and the
`updatedAt` GoTree returned. An entry edited after it was sent shows "changed since sent to GoTree" and the
button sends it again.

## Idempotency

Every story carries a stable external id, `tagebuch:<source>:<entry id>` (`gotree.ExternalID`). `<source>`
identifies the Tagebuch installation, so two installations, or a test one, cannot overwrite each other's
stories. GoTree stores it with the story, unique per tree, and offers an upsert by it (see the contract), so a
send that timed out can simply be repeated: the second attempt replaces the story the first one created.

Without the external id in GoTree, Tagebuch could only remember the story id it got back; a send whose answer
got lost would then leave a duplicate behind.

The recording is idempotent already: the same file uploaded again is the same medium, and linking it twice does
nothing.

## The recording

1. `PUT` the story (it has to exist before the recording can be linked to it).
2. Upload the audio file as it is (`journal/<account>/<year>/…webm`, WebM/Opus from the browser) with
   `POST /api/media?entityType=story&entityId=<story id>`, file name = the file's base name.
3. `PUT /api/media/{id}` with the story's title and date and the transcript (`gotree.RecordingFromEntry`). The
   transcript is Whisper's text as spoken; the corrected text is the story itself.

GoTree's default upload limit is 100 MB, Tagebuch's 200 MB; a recording over GoTree's limit is sent without
audio and the entry says so. Once #56 brings timed transcripts, Tagebuch can send Whisper's segments as WebVTT
or Whisper JSON; it keeps only the plain text today.

## People

### The account owner

Relations in Tagebuch are relative to the speaker ("Oma" is the speaker's grandmother), so every account that
sends to GoTree is linked to one GoTree person: in the account settings, the user searches GoTree's people
(`GET /api/persons?q=`) and picks themselves. Tagebuch stores the person id per account and checks it still
exists before sending (`GET /api/persons/{id}`). That person becomes the story's `authorId`.

This lives in Tagebuch, not in GoTree: a GoTree user is not necessarily a person in the tree, and several
Tagebuch accounts may share one GoTree token.

### Mentions

`gotree.Mentions` lists the entry's people to look up: pets are left out (they are not in the tree), as are
mentions with neither name nor relation ("die Kleine"); duplicates are dropped. For each mention:

1. **With a name** ("Uroma Gertrud" → Gertrud, great-grandmother): search `GET /api/persons?q=Gertrud`, ask
   `GET /api/relationship?a=<owner>&b=<candidate>` for each hit and keep those where `gotree.Fits(relation, sex,
   relationship)` holds. Fits knows the shape of every Tagebuch relation (grandmother = blood, up 2, down 0,
   female; brother-in-law = the spouse's brother or the sister's husband …); unknown sex in GoTree fits either.
   For `unknown` and `other` the name alone decides.
2. **Without a name** ("Opa", grandfather): candidates are the people around the owner
   (`GET /api/tree/<owner>?up=4&down=2&siblings=1`), filtered the same way.
3. Exactly one candidate fits: link it. None or several: the author picks one or leaves it out. Nothing is
   created in GoTree; people missing from the tree are added there by hand.

Choices the author made are remembered per account (mention → person id), so "Oma Hilde" is asked about once.

## Edits and deletes

- **Entry edited in Tagebuch** (text, title, mood, people, shared): the next send replaces title, text, date,
  mood, privacy and author. Links are merged: people Tagebuch linked before and no longer matches are removed,
  links added in GoTree by hand (people, families, events) stay. For that Tagebuch keeps the person ids it sent.
- **Story edited in GoTree**: Tagebuch sends the `updatedAt` it got last time; if the story changed in GoTree
  since, GoTree answers 409 and Tagebuch asks before overwriting.
- **Entry no longer family**, or **deleted** in Tagebuch: Tagebuch asks whether to remove the story from GoTree
  as well; the default is to keep it, since GoTree is the archive for descendants. Removing deletes the story
  and its recording if the recording is linked nowhere else.
- **Entry processed again** (new transcript): it goes back to review; once confirmed again it counts as changed.
- **Person deleted in GoTree**: GoTree drops the link itself; the next send finds no match and asks again.

## API contract

Everything below is under `/api` of the GoTree server and authenticated with
`Authorization: Bearer <token>` (#57): a token with role `edit`, bound to one tree, created by a GoTree user who
may edit it. Changes made with it appear in GoTree's change log under the token's name ("Tagebuch"). Errors are
GoTree's usual `{"error": "…"}` with 400 (validation, with the fields), 401, 403, 404, 409, 413.

### Needed from #57

- Bearer tokens accepted by every endpoint below, with the same role checks as a session.
- Failed bearer authentication throttled like logins.

### Needed from #55 (in addition to what the branch has)

- `externalId` on stories: optional string, at most 200 characters, unique per tree when not empty, returned in
  `Story` (and `StoryRef`), not editable in the UI, not exported to GEDCOM (or as `_EXID`, for a round trip).
- **Upsert** `PUT /api/stories/external/{externalId}` with the body below. Creates the story (201) or replaces
  the one with this external id (200); answers with the full `Story`. With `ifUpdatedAt` set and the story
  changed since, 409 and nothing is written.
- `GET /api/stories/external/{externalId}`: the story, or 404.
- `DELETE /api/stories/external/{externalId}`: 204, also when there was no such story. With
  `?media=orphaned` it also deletes media that were linked only to this story.

Upsert body (`gotree.Story`, plus `ifUpdatedAt` when re-sending):

```json
{
  "externalId": "tagebuch:home:42",
  "title": "Visit to Uroma",
  "text": "We visited Uroma Gertrud.\n\nShe told us about the war.",
  "date": "11 DEC 2026",
  "kind": "diary",
  "mood": "positive",
  "privacy": "family",
  "authorId": 7,
  "links": [{"entityType": "person", "entityId": 3}],
  "ifUpdatedAt": "2026-12-11T10:02:13Z"
}
```

`kind` follows the entry: diary entries become `diary` stories, memories (an entry recounting the past, as
the classifier or the author marked it) `memory` stories. For a diary entry the date is the day it was recorded,
in the server's time zone (`TZ`): a recording made just after midnight belongs to that day. For a memory it is
the entry's period, already a GEDCOM date such as `ABT 1940` or `BET 1960 AND 1969`, and empty when the period
is unknown; the recording itself keeps the day it was made (`gotree.RecordingFromEntry`). The text goes in
unchanged; spoken text rarely contains Markdown.

The entry's places are not sent: GoTree's `placeId` refers to a place record in the tree, and matching place
names to those records (search, ambiguity, creating missing places) is left for later. Topics have no
counterpart in GoTree.

### Used as they are

| Call | Use |
|---|---|
| `GET /api/persons?q=<name>&limit=20` | Candidates for a named mention; `items[]` with `id`, `givenNames`, `surname`, `sex` |
| `GET /api/persons/{id}` | Check the account owner still exists |
| `GET /api/tree/{id}?up=4&down=2&siblings=1` | Candidates for a mention without a name |
| `GET /api/relationship?a=<owner>&b=<candidate>` | Whether the candidate fits the relation |
| `POST /api/media?entityType=story&entityId=<id>` | Upload and link the recording; 201 new, 200 known |
| `PUT /api/media/{id}` | `{"title", "date", "description", "transcript"}`; replaces all four |

Nice to have: `GET /api/relationship?a=<owner>&b=1,2,3` for several candidates at once, since each call builds
the family graph of the whole tree.

`internal/gotree.Client` is the Go side of this contract. It has no HTTP implementation yet, because neither the
stories nor the tokens are on GoTree's main branch.

## Configuration (not added yet)

| Setting | Environment | Default |
|---|---|---|
| GoTree address | `TAGEBUCH_GOTREE_URL` | –, the hand-over is off without it |
| API token (role `edit`) | `TAGEBUCH_GOTREE_TOKEN` | – |
| Source in external ids | `TAGEBUCH_GOTREE_SOURCE` | generated once and kept in the settings table |

Like the other services, admins could set address and token in the app (⚙ → Services) with a connection test
(`GET /api/health`, then `GET /api/persons?limit=1` to check the token). The person each account is linked to,
the per-entry state and the remembered person choices need a migration once the hand-over is built.

## Open questions

1. **Unshared family entries:** send them at all? GoTree's `private` means "all editors of the tree", not "only
   me". Alternatives: only shared entries go over, or GoTree gets a third privacy level ("author only").
2. **Manual or automatic:** is the manual button enough to start with, and should automatic sending be a
   per-account option or not exist?
3. **One token or one per account:** one token for the whole installation is simplest; one per account shows in
   GoTree's change log who sent what, but every family member then needs a GoTree login.
4. **Deletes:** keep the story in GoTree when an entry is deleted in Tagebuch (proposed), remove it, or ask
   every time?
5. **External id and upsert:** is adding `externalId` with `PUT /api/stories/external/{id}` to GoTree acceptable,
   or should Tagebuch get by with the story id it remembers (risk of duplicates after a lost answer)?
6. **Edits on both sides:** is "Tagebuch overwrites title and text, asks first if GoTree changed them" right, or
   should a story be read-only in GoTree once it came from Tagebuch (or Tagebuch stop sending after GoTree edits)?
7. **The recording:** is the WebM/Opus file fine for the archive (#56 says Opus is), and should a recording over
   GoTree's upload limit be skipped or GoTree's limit raised?
8. **Places:** should Tagebuch look up an entry's first place in GoTree's places and set `placeId` when exactly
   one matches, or leave places to be added in GoTree by hand?
9. **Speaker:** once #56 links recordings to the person speaking, the account owner is the speaker; should that
   be set too?
