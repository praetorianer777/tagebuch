# Handing family entries over to GoTree

Confirmed family entries can go to [GoTree](https://github.com/praetorianer777/GoTree), the family tree app, as
stories linked to the people they are about, so descendants can browse them with the voice that told them. This
document describes how the hand-over works and which parts of GoTree's API it uses.

The code: `internal/gotree` builds the story (`FromEntry`, `RecordingFromEntry`, `Mentions`), checks relations
(`Fits`) and talks to GoTree (`HTTP`, implementing `Client`); `internal/gotree/gotreetest` is a fake GoTree for
tests. `internal/bridge` does preview and send with the store; `internal/api/gotree.go` has the endpoints, the
web app `GoTreeSelf` (account) and `GoTreeSend` (entry page).

GoTree needs a version that has external ids on stories (after 0.1.0; on main since `0d38b9e`).

## Decisions

1. **One token for the installation.** An admin enters GoTree's address and an API token with the preset `edit`, or the scopes listed in the README, under
   ⚙ → Admin → Services → GoTree, or sets `TAGEBUCH_GOTREE_URL` and `TAGEBUCH_GOTREE_TOKEN`. The token is stored like the
   other service keys: never sent back to a browser, never logged. Every change shows in GoTree's change log
   under the token's name, not the Tagebuch account; Tagebuch logs who sent which entry.
2. **Each account picks itself** in GoTree (⚙ → People, search by name). The person becomes the story's
   `authorId` and the anchor for relations. It lives in Tagebuch, since a GoTree user need not be a person in the
   tree.
3. **Manual only.** “Send to GoTree” on a confirmed family entry, for its author only, once GoTree is set up and
   the author picked themselves. Nothing is sent automatically.
4. **Preview first.** The author sees title, date, author, privacy and, per person, who in the tree fits, and
   picks or leaves out before anything is sent. Nothing is ever created among GoTree's people.
5. **Unshared entries go too**, as `private` stories. GoTree's `private` means every editor of the tree, not only
   the author; the entry page and the preview say so.
6. **Edits on both sides.** Sending again replaces the story. If it was edited in GoTree since the last send,
   the preview says so and sending needs an explicit “overwrite”.
7. **Deletes.** An entry deleted in Tagebuch, or no longer marked family, keeps its story in GoTree; Tagebuch
   does not ask. GoTree is the archive for descendants. (Tagebuch's record of the send goes with the entry.)
8. **Places** are not mapped yet; **topics** have no counterpart in GoTree.
9. **Failures** come back as typed errors (below). Once GoTree has the story, Tagebuch stores its id before it
   uploads the recording, so a failed upload leaves an entry marked “recording pending” that the next send
   completes.

## Setup and connection test

`POST /api/settings/test/gotree` (admins) checks, without changing anything in GoTree:

1. `GET /api/health`: unreachable → `gotree_unreachable`.
2. `GET /api/openapi.json` lists `/api/stories/by-external/{externalId}`: otherwise `gotree_too_old`.
3. `GET /api/persons?limit=1` with the token: 401 → `gotree_bad_token`.
4. The scopes, each probed with id 0, which never exists: `GET /api/persons?limit=1`, `GET /api/tree/0`,
   `GET /api/relationship?a=0&b=0`, `PUT /api/stories/0` and `PUT /api/media/0` with `{}`. GoTree checks a
   token's scopes before it looks for the record, so a token that has them gets a 4xx other than 403 and nothing
   is written. A 403 with `missingScopes` (GoTree 0.4 and later) collects them into `gotree_missing_scopes`; a
   plain 403, from an older GoTree's read token or a user who may not edit, is `gotree_read_only`.

Success reports GoTree's version and how many people the tree has.

The external ids need a part that identifies the installation, so two installations, or a test one, cannot
overwrite each other's stories. It is generated once (12 hex digits) and kept in the settings table as
`gotreeSource`; it is not shown or editable, because changing it would make GoTree take every entry sent again
for a new story. Backups include it.

## Which entries go over

Confirmed entries marked **family** (`gotree.Eligible`), by their author. `shared` decides GoTree's privacy:
shared → `family`, otherwise `private`.

## The account owner

`GET /api/me/gotree` → `{"configured": bool, "person": {"id", "name"} | null}`;
`GET /api/me/gotree/persons?q=` searches GoTree (any account, as every account needs to find itself; it shows the
names of the tree's people to everyone with a Tagebuch login); `PUT /api/me/gotree` with `{"personId"}` checks the
person exists in GoTree and stores id and name (`users.gotree_person_id`, `gotree_person_name`);
`DELETE /api/me/gotree` removes it. Preview and send check that the person still exists
(`gotree_person_gone` if not).

## Preview: finding the people

`GET /api/entries/{id}/gotree` (author only; 404 for anyone else, like the other entry endpoints).
`gotree.Mentions` lists the entry's people (pets, mentions with neither name nor relation and duplicates left
out; persons split from a group mention are already single rows). For each:

1. **With a name**: `GET /api/persons?q=<name>&limit=20`. For relations with a shape (grandmother, uncle,
   brother-in-law …) each hit whose sex can fit (`gotree.MayBe`) is checked with
   `GET /api/relationship?a=<owner>&b=<hit>` and `gotree.Fits`; for `unknown` and `other` the name alone
   decides. Hits that fit are `candidates`, the others `others` (same name, other relation), so the author can
   still pick one when the relation in Tagebuch or the tree is off.
2. **Without a name** (“Opa”): the people around the owner, `GET /api/tree/<owner>?up=4&down=2&siblings=1`,
   filtered the same way; no `others`. Relatives by marriage outside that graph (an aunt's husband) are only found
   by name.
3. **Proposal**: for an entry sent before, the author's pick for this mention at that send, a person or left out
   (`source: "sent"`), so a resend never links someone again that the author left out; then the person the author
   picked for this mention in other entries (`source: "remembered"`); then the only candidate
   (`source: "match"`); else none. A picked person is proposed also when not among the hits, as long as it still
   exists in GoTree; one deleted there counts as no pick. Mentions added to the entry since the last send have no
   pick yet and are matched as for a first send.

Each relationship is asked once per preview. The answer also has the story's title, GEDCOM date, kind, mood,
privacy and author, and, if the entry was sent before, `sent`: story id, time, recording state, `changedHere`
(entry edited since), `changedThere` (story's `updatedAt` in GoTree differs from the one after the last send) and
`goneThere` (story deleted in GoTree; sending makes it again).

Choices are remembered per account in `gotree_choices` under `gotree.ChoiceKey`: the name as the person memory
folds it, plus the relation (`greta|daughter`, `|grandfather`), so Greta the daughter and Greta the cousin stay
apart. Every person sent is remembered; “leave out” forgets the choice.

## Sending

`POST /api/entries/{id}/gotree` with
`{"persons": [{"name", "relation", "personId"}], "overwrite": bool}` (`personId` 0 leaves the person out; picks
for mentions the entry no longer has are ignored):

1. `GET /api/stories/by-external/{externalId}`; if Tagebuch sent the story before and its `updatedAt` changed,
   409 `gotree_changed_there` unless `overwrite`.
2. `PUT /api/stories/by-external/{externalId}` with `gotree.FromEntry`'s story. **Links are merged**: the persons
   picked now, plus every link of the story in GoTree that Tagebuch did not send last time (people, families and
   events linked by hand in GoTree stay; people Tagebuch linked before and are no longer picked go). Tagebuch keeps
   the person ids it sent for that.
3. Store the state (`gotree_stories`: story id, recording `pending`, sent at, GoTree's `updatedAt`, the entry's
   `updated_at`, the person ids sent, and the pick per mention including those left out or not sent at all, as 0)
   and the choices.
4. `POST /api/media?entityType=story&entityId=<story id>` with the recording. GoTree takes WebM for video unless the
   file name ends in `.weba`, so a WebM recording goes as `<base>.weba`; M4A, Ogg, MP3 and WAV keep their names.
   GoTree keeps a file once per content, so sending again returns the same medium. 413 → the story stays without
   the recording (`too_large`); a missing file here → `missing`. If an earlier send got the recording over, it is
   still linked to the story: then it stays `sent`, keeps its medium id and gets the current metadata.
5. `PUT /api/media/{id}` with title, recording day and the entry's corrected text as transcript (`gotree.RecordingFromEntry`).
6. `GET` the story again and store its `updatedAt`, since linking the recording may change it. This also happens
   when the recording step failed. Until a read-back succeeds the stored `updatedAt` is empty (unverified), and an
   unverified state never counts as “changed in GoTree”; the next send that can read it back verifies it again.

The answer is `{"entry", "storyId", "audio"}`. The handler finishes a send even when the browser goes away
(15 minutes at most).

`externalId` is `tagebuch:<source>:<entry id>`, percent-escaped as one path segment. The story body:

```json
{
  "externalId": "tagebuch:3f9a1c0b7e2d:42",
  "title": "Visit to Uroma",
  "text": "We visited Uroma Gertrud.\n\nShe told us about the war.",
  "date": "11 DEC 2026",
  "kind": "diary",
  "mood": "positive",
  "privacy": "family",
  "authorId": 7,
  "links": [{"entityType": "person", "entityId": 3}]
}
```

Diary entries become `diary` stories dated by the recording day in the server's time zone (`TZ`); memories
become `memory` stories dated by their period (`ABT 1940`, `BET 1960 AND 1969`), empty when unknown. The
recording keeps the day it was made. The text goes in unchanged.

## Entry state in the app

Entries carry `gotree: {"storyId", "sentAt", "changed", "audio"}` once sent, for their author only (dropped for
everyone else, also on shared entries). `GET /api/entries?gotree=pending` lists the author's confirmed family
entries never sent, edited since (`changed`), or with the recording still pending. The diary shows a filter
“Not yet in GoTree” and the markers “In GoTree” / “Changed since sent”.

## Errors

| Code | HTTP | When |
|---|---|---|
| `gotree_off` | 409 | No address or token set |
| `gotree_no_person` | 409 | The account has not picked itself |
| `gotree_person_gone` | 409 | That person was deleted in GoTree |
| `gotree_not_eligible` | 409 | Entry not confirmed or not family |
| `gotree_changed_there` | 409 | Story edited in GoTree, send without `overwrite` |
| `gotree_unknown_person` | 400 | Picked oneself as a person GoTree does not have |
| `gotree_unreachable` | 502 | No answer from GoTree (`detail`) |
| `gotree_bad_token` | 502 | 401 from GoTree |
| `gotree_missing_scopes` | 502 | 403 from GoTree naming the scopes the token lacks (`scopes`) |
| `gotree_read_only` | 502 | Any other 403 from GoTree |
| `gotree_rejected` | 502 | 400/409/415/422 from GoTree (`detail` with the fields) |
| `gotree_failed` | 502 | Anything else (`status`, `detail`) |

GoTree's 401 is never passed on as 401, which would log the user out of Tagebuch.

## GoTree's API as used

Everything is under `/api` and authenticated with `Authorization: Bearer <token>` except health and the API
description.

| Call | Use |
|---|---|
| `GET /api/health`, `GET /api/openapi.json` | Connection test |
| `GET /api/persons?q=<name>&limit=20` | Picking oneself; candidates for a named mention |
| `GET /api/persons/{id}` | Check a picked person exists |
| `GET /api/tree/{id}?up=4&down=2&siblings=1` | Candidates for a mention without a name (`persons` keyed by id) |
| `GET /api/relationship?a=<owner>&b=<candidate>` | Whether the candidate fits the relation |
| `GET`/`PUT /api/stories/by-external/{externalId}` | Read and upsert the story (201 created, 200 replaced) |
| `POST /api/media?entityType=story&entityId=<id>` | Upload and link the recording; 201 new, 200 known, 413 too large |
| `PUT /api/media/{id}` | `{"title", "date", "description", "transcript"}` |
| `GET /api/tree/0`, `GET /api/relationship?a=0&b=0`, `PUT /api/stories/0`, `PUT /api/media/0` | Scope check in the connection test (never writes) |

Not used: `DELETE /api/stories/by-external/{externalId}` (stories stay), places (`placeId`).

## Later

- Look up an entry's places among GoTree's places and set `placeId` when exactly one matches.
- Timed transcripts (WebVTT) and the speaker once GoTree has them (#56).
- `GET /api/relationship` for several candidates at once would save calls; each builds the tree's family graph.
- A page to review and forget the remembered GoTree choices, like the known people.
