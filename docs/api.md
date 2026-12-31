# API contract (PoC)

Source of truth for all JSON shapes: `internal/engine/contract.go`. TS types are generated from it
into `web/src/api/types.gen.ts` (`just gen-types`).

**Text is language-neutral** (see `docs/i18n.md`): the engine never sends sentences. Player-facing
text is a `Msg` (`{"key": "log.draftPick", "args": {...}}`) in `log[].msg`, `phase.title`,
`phase.prompt`, `competition.notes`, `activeEreignisse` and `ereignis.details`; the UI renders it per
language. Data names (`name`, `description`, `ability`, `info`, `reward`, `text`, …) are German
fallbacks only; the UI looks up the translated text by id (`station.id`, `competition.id`,
`boat.defId`, `race.nameKey`, `mission.id`, `phase.selectionId`, `ereignis.id`, event `type`,
trainer `id`).

## Endpoints

The game token goes in the header `X-Game-Token: <token>` ("bearer token" below). The server
also accepts `Authorization: Bearer <token>`, but the web client does not use it: on the deployed site
`Authorization` carries the HTTP Basic Auth login, and a Bearer header would replace it.

| Method | Path                         | Body                                                                         | Response                                                                                                                                                                                              |
| ------ | ---------------------------- | ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| POST   | `/api/games`                 | `{"playerName": "Vera", "seed": 123 (optional), "bots": 2, "guests": false}` | `{"gameId", "playerId", "token", "view": GameView}`                                                                                                                                                   |
| GET    | `/api/games/{id}`            | header `X-Game-Token: <token>`                                               | `GameView` for the token's player                                                                                                                                                                     |
| POST   | `/api/games/{id}/decisions`  | `Decision` (bearer token)                                                    | `GameView` after bots acted and stations resolved as far as possible                                                                                                                                  |
| GET    | `/api/games/{id}/log`        | bearer token                                                                 | `{"log": LogEntry[], "results": CompetitionResult[]}`                                                                                                                                                 |
| POST   | `/api/games/{id}/suggestion` | partial `Decision` or `{}` (bearer token)                                    | `Decision` proposed for the token's open training or regatta phase (not submitted); 404 `err.noSuggestion` in other phases, 409 when it is not the player's turn or the draft's `phaseId` is outdated |
| GET    | `/api/catalog`               | –                                                                            | `CatalogView` (`{"rowers", "boats", "trainers", "events": EventTypeView[]}`, from `engine.Catalog()`)                                                                                                 |

The suggestion backs the "Auto" buttons of the training and lineup screens (`bot.Suggest`, no
randomness, the player's view only): training spends the points like a Taktiker bot; a regatta gets
the best trainer and a lineup that fills races by seats (8, 4, 2, 1; among equal sizes the race with
fewer eligible rowers first), each with the strongest free eligible rowers and the most valuable
free own boat. The body is what the player has set so far, open seats as `""` in `rowerIds`. The
proposal keeps it and only fills in the rest: started races are completed first, and seated rowers,
boats, cox and trainer stay. It changes only what the rules do not allow (e.g. a mixed crew that
cannot be completed around the picks); a started race that cannot be manned is left out. The wasm
build exposes it as `getSuggestion(gameId, token, draft)`.

### Multiplayer lobby (HTTP server only; the wasm build has no multiplayer)

| Method | Path                       | Body                                                         | Response                                             |
| ------ | -------------------------- | ------------------------------------------------------------ | ---------------------------------------------------- |
| POST   | `/api/lobbies`             | `{"playerName", "seats": 2..5, "guests": false, "mode": ""}` | 201 `{"gameId", "playerId": "p1", "token", "lobby"}` |
| POST   | `/api/lobbies/{code}/join` | `{"playerName"}`                                             | 201 same shape, next seat (`p2`, `p3`, …)            |
| GET    | `/api/games/{id}/lobby`    | bearer token                                                 | `LobbyView` (also after the start, then incl. bots)  |
| POST   | `/api/games/{id}/start`    | bearer token of the host (`p1`)                              | `GameView`; free seats are filled with bots          |
| GET    | `/api/games/{id}/events`   | `?token=<token>` (query, not header)                         | `text/event-stream` of change notifications          |

`mode: "mord"` opens the spin-off **Mord auf der Wanderfahrt** (3..6 seats, UI at `/mord/`): only
`murderday`, `murderclip` (`phase.murder.clip` → `clipIds`) and `murdervote` phases, then `gameover`, whose `phase.murder` has the solution and
`scores`. `mode` is also in `LobbyView` and `GameView`; an unknown one is `err.gameMode` 400.

`LobbyView` = `{gameId, code, seats, players: [{id, name, isBot}], you, host, started}` (Go:
`gameservice.LobbyView`, TS: `web/src/api/client.ts`). Join codes are 6 characters without
look-alikes; case, spaces and dashes are ignored. Until the start, `GET /api/games/{id}` answers 409
`err.gameNotStarted` (the UI shows the lobby). Errors: `err.seatCount` 400, `err.lobbyNotFound` 404,
`err.lobbyFull` / `err.lobbyStarted` 409, `err.notHost` 403. A lobby always gets a random server
seed: a `seed` in the create body is ignored (the host could otherwise predict every hidden draw;
only solo games honour `seed`). Every human seat decides itself; the
phase resolves when all humans have decided (bots answer at once), so `phase.waiting` +
`players[].decided` drive the "waiting for …" screen.

**Change events.** `GET /api/games/{id}/events?token=…` is a Server-Sent Events stream for one
player of the game (lobby or running). EventSource cannot send headers, so this endpoint, and only
this one, takes the token as a query parameter; it is checked like the bearer token (401
`err.noToken` / `err.badToken`, 404 `err.gameNotFound`). After every saved change of the game (join,
start, decisions incl. the bot moves that follow) the server sends

```
event: change
data: <version>
```

where `version` counts the game's changes since the server started (only increasing within one
connection; versions in between may be skipped). The payload carries no state: the client refetches
`GET /api/games/{id}` and `GET /api/games/{id}/lobby`. The stream opens with `retry: 3000` and a
`: connected` comment and sends a `: ping` comment every 25 s so proxies keep it open. The UI
(`web/src/api/useGameEvents.ts`) refetches on every event and on each (re)connect, and polls every
15 s while the stream is connected, every 2 s otherwise.

Turn timeout (server flag `-turn-timeout`, default 10m, 0 = off): when a started multiplayer game
with at least two human seats has waited on the same phase for longer than the timeout, the server makes a bot decision (same
bot as the bot seats) for every human who has not decided, lets the bots continue and saves. The
clock starts when the phase begins and lives in memory, so a server restart restarts it. Solo
games and lobby games with a single human are never affected. The player keeps the seat; the next
phase waits on them again.

Last player (server flag `-last-player-timeout`, default 60s, 0 = off): once such a game waits for a
single human, that player has this long to decide, in every phase. `GameView.turnLeftMs` is the time
left for all players' views; it is missing while no countdown runs. In the draft each human pick gets
the full time. At zero the UI completes the player's training or lineup draft with the suggestion and
submits it; if no decision arrives within 5 s, the server makes a bot decision as above. A restart of
the server restarts the countdown.

Stuck bots: if a bot fails during a request, the game is saved waiting on that bot and the request
answers 500 `err.botFailed`. The server janitor runs the bots of such games again on every sweep
(every 30 s) and saves when they moved; loading a game file (or `importGame` in the wasm build)
also lets the bots catch up.

Old games (flags `-finished-max-age`, default 168h, and `-idle-max-age`, default 720h, 0 = off): a
finished game without activity for `-finished-max-age`, and any game or lobby without activity for
`-idle-max-age`, is dropped with its game file. Activity is creating, joining, starting and human
decisions; after a restart the clock continues from the file's `updatedAt`. Afterwards the tokens
answer 404 `err.gameNotFound`.

A failed save (500 `err.saveFailed`) leaves the game as it was before the request, so the client
can send the same decision again.

Stale lobbies (flag `-lobby-max-age`, default 24h, 0 = off): a lobby that was not started within
that age is dropped together with its join code and game file; afterwards join answers 404
`err.lobbyNotFound` and the tokens answer 404 `err.gameNotFound`.

Errors: HTTP 4xx/5xx with `{"error": "<message key>", "msg": Msg}` (the wasm transport returns the
same in its envelope). A decision with a stale
`phaseId` returns 409. A request body over 64 KiB returns 413 `err.bodyTooLarge`, an unreadable
one 400 `err.badRequestBody`.

Rate limit (HTTP server only): `POST /api/games`, `POST /api/lobbies` and
`POST /api/lobbies/{code}/join` share a token bucket per client IP (flags `-create-rate`, requests
per minute, default 10, 0 = off; `-create-burst`, default 10). The client IP is the first
`X-Forwarded-For` entry (set by Traefik) or else the connection's address. Over the limit the
answer is 429 `err.rateLimited` with a `Retry-After` header (seconds).

## Phase model

The game is a sequence of calendar stations. Each station opens one or more phases. A phase needs a
decision from every player (bots decide instantly server-side). When all are in, the engine
resolves and opens the next phase.

- Station types map to phases: `setup` → ack; `training`/`camp` → training; `selection` → selection;
  `event` → ack (reveal; plus `eventswap` for a player who got a Tausch card); `ereignis` → ack
  (reveal); `regatta`/`ergocup`/`jtfo` → regatta, then an ack phase showing `lastResult`, then a
  `draft` phase.
- **Draft is sequential**: the phase lists `draftOrder`; only the player on turn decides, others
  see `waiting: true`. Bots ahead of a human pick immediately, so the human sees the reduced offer.
- After the final RVB-Endspurt result: `gameover` with `winners`.
- Draft: each pick is its own phase (new `phaseId`); no draft after the final competition.
  A `DraftCard` with `personal: true` is offered only to the player on turn (the eights
  Pizza-Express and Paintrain for human players in the last draft before the RVB-Endspurt); taking
  one uses up the pick and
  leaves the open offer for the others. That draft opens even when the pool is empty.
- Ergo races (`class: "ergo"`) have 1 seat, or 4 in the ergo fours of the Osnabrücker Ergo-Cup: use
  `seats`, not the class, for the crew size.
- Entries: `boatId` is empty for ergo races and eights (`class: "8x"`: the player's best own
  eight rows, Kraftwerk or a bought Pizza-Express / Paintrain; the result's `boatId` names it), and may be empty
  in races with `loanBoat: true` (JTFO and Hildesheim: a loan boat is used; it is not an own boat,
  so any number of entries may use one).
- Coxswains: `race.cox` is `required` (Kinder fours, the Mixed-Achter), `optional` (other water
  fours) or absent (no cox). `entry.coxId` names the cox: any own rower, whatever age or gender,
  also one who rows in another race or coxes another one, but not one of this entry's `rowerIds`
  (`err.coxRequired`, `err.coxNotAllowed`, `err.coxInCrew`). The cox is not a seat: `rowerIds`
  still has `seats` rowers. The result row lists it in `coxIds` (all coxes on the JTFO `team`
  row) and its part in `cox`.
- Medals: an `EntryResult` with `medal` set also has `medals`, the number of medals it wins (one
  per crew member and one per cox: 1x → 1, 2x → 2, 4x → 4, coxed 4x → 5, Mixed-Achter → 9, JTFO
  team row → team size plus coxes, on top of the race medals). Player `gold`/`silver` count
  medals, not placements.
- Engine errors: `engine.ErrStalePhase` → 409; `*engine.ValidationError` (a `Msg`) → 400.
- Hidden info: other players' regatta decisions are never in a view before resolution.
- Guest crews (Gastmannschaften): off by default. A game created with `"guests": true`
  (`engine.Config.guests`, shown as `GameView.guests` and `LobbyView.guests`) lets real clubs
  start: every contested race whose `competitions.json` entry lists `guests` (club IDs from
  `guests.json`, at most 2) has one extra `EntryResult` per club with `playerId: ""` and
  `guest: "<club name>"` (a proper name, shown untranslated). It is ranked like a player entry (it
  can take gold or silver away) but never scores points; it has no incident. At JTFO the guests are
  schools; each appears in its race rows and, summed per school, in the `team` row. JTFO race rows
  award medals like any race; the `team` row's medal comes on top (one per team member). Without
  guests the guest Ereignisse (Starke Gäste, Gäste im Stau) are never drawn.
- **Phase hints** (no client-side guessing): `phase.stage` refines ack phases (`setup`, `event`,
  `ereignis`, `minigame`, `result`; on `result` the view's `lastResult` is this station's result).
  `phase.newEvents` lists the viewer's event cards dealt at this event station, `phase.ereignis`
  (`{name, description}`) the drawn Ereignis. On a selection, `phase.selectionAges` (if set) lists
  the only age groups that may be picked, and `phase.count` is already capped by the viewer's
  eligible rowers. `phase.miniGame` (`{game, tries, rewards, stat}`) means the picked rowers play a
  mini game: `game` is `hoops` (Korbwurf, Basketballturnier: throws and hits, easier with Technik)
  or `ergo` (Ergo-Sprint, WR5: strokes and clean strokes, easier with Kraft). The decision may carry
  `throws` (`[{rowerId, thrown, hits}]`, at most one per picked rower,
  `0 ≤ hits ≤ thrown ≤ phase.miniGame.tries`). The engine simulates all missing tries from `stat`,
  so `rowerIds` alone is a legal decision; `rewards[hits]` is the Motivation gained. An ack phase
  with stage `minigame` follows, whose prompt lists the viewer's results. `throws` at any other
  selection is rejected.
  A camp with `phase.minRowers` takes at least that many different rowers (capped by the
  viewer's roster; `err.campMinRowers`). After the Kassel camp (`minRowers = maxRowers = 6`) a
  selection phase with `phase.miniGame.game = "volleyball"` and `phase.team` (the viewer's camp
  rowers) follows: `rowerIds` must be exactly `team` (`err.volleyballTeam`), `throws` are not
  allowed, and the decision may carry `rallies` (`{played, won}`,
  `0 ≤ won ≤ played ≤ phase.miniGame.tries`, `err.ralliesCount`). The engine simulates the
  missing rallies from the team's mean `stat`; every team rower gains `rewards[won]` Motivation.
  `rallies` anywhere else is rejected (`err.ralliesNotAllowed`).
  The Wanderfahrt selection is followed by the Mörderspiel, described by `phase.murder`: per day a
  phase `murderday` (`places`: every own rower without `out` exactly once, `err.murderPlaces`;
  `showClip` only by the murderer's owner, `err.murderClip`; players without rowers left are not
  asked) and `murdervote` (`accusedId`: a rower without `out`, `err.murderAccused`), at the end an
  ack with stage `murder`. `phase.murder.murdererId` is only sent to the murderer's owner until
  that last stage. `phase.draftTurn` is the index into `draftOrder` of the
  open pick (omitted = 0; `draftOrder` can name a player twice after a Sponsor Ereignis).
- **Scoring hints** for lineup estimates: `competition.context` is matched against
  `TrainerEffect.context`, `competition.cityBoatMod` is added to städtische Boote.
  `competition.weights` are the effective weights (competition weight + `rules.json`
  `baseStatWeight`, so every stat is listed, + Ereignis modifiers); `competition.crewAggregation`
  says per stat how it is aggregated over a crew (`mean`, `median`, `meanMedian` = (mean + median)
  / 2, `medianMax` = (median + max) / 2; the median of an even count is the mean of the middle
  two). Per race: `boatScale` and `trainerScale` (may be fractional) multiply the boat value and
  the per-seat trainer effect (`rules.json` `boatValuePerSeat`/`boatValueFactor`,
  `trainerPerSeat`/`trainerFactor`), `fixedBoatValue` is the base value without a chosen boat (the
  viewer's best eight, loan boat) and `guests` (`[{name, score}]`) the guest crews with their totals; `coxScale` (races
  with a cox, `rules.json` `coxFactor`) multiplies the cox's weighted Technik + Motivation.
  Entry total = round(seats × Σ weight_s · aggregate_s) + round((weights.technik · cox Technik +
  weights.motivation · cox Motivation)·coxScale) + round(boat·boatScale) + round((trainer effect +
  trainer.mood)·trainerScale) + round(trainer age bonus) + event bonus − penalty. A
  `TrainerEffect` with `ages` is an age bonus: it is not part of the per-seat effect but counts
  once per crew rower of one of those ages (× `trainerScale / seats`). `entry.crew` is the rounded
  crew part.
- **Venue and distance**: calendar `StationView`s of competition stations and `phase.competition`
  carry `venue` (a proper name such as "Maschsee, Hannover", not translated) and `distance` (race
  length in metres). Both are omitted when unknown or not a competition (`competitions.json`).
- **Trainer mood**: every `TrainerView` (team cards, draft offer) carries `mood` (Laune, public,
  rules.json `trainerMood`, −2…+2) and `moodTrend` (change at the last section start, for a trend
  arrow). The mood is added to the per-seat trainer effect of every entry with that trainer, also
  when no effect matches; it changes only when a new section begins. Catalog trainers have 0/0.
- **Siegesmotivation**: every `RowerView` (own and opponents' cards) carries `winMotivation` (the
  temporary Motivation bonus after a gold or silver placement, rules.json `winMotivation`, 0/absent
  when inactive) and `winMotivationLeft` (scored competitions it still counts in, the next one
  included). `stats.motivation` already includes it, so lineup estimates need no extra term; `base`
  does not. It is neither trainable nor swappable and never stacks (a new win resets the duration).
- `activeEreignisse` lists pending Ereignisse that a later station will still apply. The engine
  no longer draws water / ergo cards whose next competition is of the other kind, nor modifiers
  without a consuming station; the filter here stays as a fallback. Competition modifiers
  (weights, Krebs / Materialschaden chance, city boats, guest strength) appear in
  `competition.notes`; guest modifiers are already part of `race.guests[].score`.
- **No nulls**: every non-`omitempty` slice/map in a view is serialized as `[]`/`{}` (e.g. a race
  without entries has `"entries": []`); fields marked optional in the TS types may be absent.
- Saved games (`gameservice.Snapshot`: server files, WASM localStorage) carry a `version`. It is
  bumped when a rule change makes old decision logs replay differently (2: per-mille incidents, no
  Motivation training, Hildesheim loan boats; 3: season-aware Ereignisse, larger event and Ereignis
  decks, trainer mood; 4: temporary Siegesmotivation, weaker guest crews, shorter regular regattas;
  5: Krebs chance scaled by boat size and crew Technik, Seelenzwilling links a teammate, Wanderfahrt
  for Junioren only; 6: named city boats dealt at random with values 1/2/4, loan boats worth 0,
  own eights Kraftwerk / Paintrain, boat values count once instead of twice per seat; 7: Hannover
  content pack; 8: premium boats Vierer mit Freunden and Blitz; 9: trainer age bonuses; 10: trainer id `frau-lincke`;
  11–14: see `SnapshotVersion` in `internal/gameservice/snapshot.go`; 15: mutual Seelenzwilling
  cards no longer mirror training twice, a Sponsor extra pick is no longer lost when no draft opens;
  16: per-stat crew aggregation with every stat weighted +1, Krebs by the weakest Technik, boat and
  trainer factor 2.5, retuned guest crews; 17–19: see `snapshot.go`; 20: coxswains; 21: guest crews are real clubs per race and
  only play when the game asks for them; 22: see `snapshot.go`; 23: RV Humboldtschule is no guest club, SRV
  Schillerschule is one; 24: Mörderspiel on the Wanderfahrt; 25: see `snapshot.go`; 26: only
  Mord games, seasons of version 25 still load).
  Importing an older version fails with `err.snapshotOld`.
- Bots: `internal/bot.Decide(g, playerID, personality, rng)` (`Taktiker` / `Bauchgefuehl`,
  `bot.PersonalityFor(seat)`); the bot RNG is separate from the game RNG.
