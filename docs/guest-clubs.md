# Guest clubs (Gastmannschaften)

With the start option "Gastmannschaften" on, real clubs start as guest crews (`internal/data/guests.json`,
`competitions.json` race `guests`). This file records where the clubs and their strengths come from.

## Method

- Sources: public result and entry lists of the real events (2023–2026, see below), extracted with
  `pdftotext -layout`, about 6,700 junior placings (Kinder, Junioren B/A; seniors, masters and handicap
  races left out).
- Picks per race: clubs that really entered the same age group, gender and boat class at that
  competition's real event (at most 2), ranked by how well the race matches, then by number of entries.
  RV Humboldtschule Hannover is never a guest; its boats still count for the other clubs' places. At JTFO the guests are
  schools (merged with their school rowing clubs), at the Bundeswettbewerb state teams.
- Strength: per club the mean normalized place `(n − p) / (n − 1)` over all heats with at least two
  finishers, each club counted once per heat with its best boat (`score`, 0 = always last, 1 = always
  first). `offset = round₀.₅((score − 0.55) × 8 × races / (races + 5))` stat levels, so clubs with few
  heats are pulled towards 0. The offset is added to the guest stat level (`docs/poc-rules.md` 4.6).

## Clubs

| Club                                       | Offset | Score | Heats |
| ------------------------------------------ | -----: | ----: | ----: |
| Essener RRV                                |   +1.5 |  0.74 |    30 |
| Hildesheimer RC                            |   +1.5 |  0.84 |     8 |
| SV Scharnebeck                             |   +1.5 |  0.92 |     6 |
| Zschornewitzer RC im SV Turbine            |   +1.5 |  0.77 |    56 |
| Bessel-RC Minden                           |   +1.0 |  0.70 |   236 |
| Lüneburger RC Wiking                       |   +1.0 |  0.69 |    43 |
| RC Tegel                                   |   +1.0 |  0.73 |    30 |
| RJ Mecklenburg-Vorpommern                  |   +1.0 |  0.70 |    11 |
| RJ Sachsen-Anhalt                          |   +1.0 |  0.75 |    13 |
| RK am Wannsee                              |   +1.0 |  0.69 |    40 |
| Ruderklub am Baldeneysee Essen             |   +1.0 |  0.70 |    13 |
| WSV Mülheim                                |   +1.0 |  0.73 |    21 |
| Berliner RJ                                |   +0.5 |  0.64 |    12 |
| Elmshorner Ruder-Club                      |   +0.5 |  0.66 |    13 |
| Helene-Lange-Schule Oldenburg              |   +0.5 |  0.66 |    10 |
| Hessische RJ                               |   +0.5 |  0.67 |    11 |
| RK Normannia Braunschweig                  |   +0.5 |  0.61 |    49 |
| RR Angelaschule Osnabrück                  |   +0.5 |  0.60 |    44 |
| RR Carolinum Osnabrück                     |   +0.5 |  0.65 |   146 |
| RV Friedrichsgymnasium Kassel              |   +0.5 |  0.64 |    88 |
| RV Weser Hameln                            |   +0.5 |  0.61 |    67 |
| SRV Bismarckschule Hannover                |   +0.5 |  0.64 |   156 |
| TV Kupferdreh                              |   +0.5 |  0.64 |     5 |
| Allgemeiner Alster-Club / Norddeutscher RB |   +0.0 |  0.56 |    75 |
| Brandenburgische RJ                        |   +0.0 |  0.54 |    14 |
| Deutscher RC Hannover                      |   +0.0 |  0.52 |   124 |
| Hannoverscher RC                           |   +0.0 |  0.57 |   195 |
| Osnabrücker RV                             |   +0.0 |  0.53 |    39 |
| RJ Sachsen                                 |   +0.0 |  0.55 |    11 |
| RV Großes Freies Lehrte-Sehnde             |   +0.0 |  0.56 |    72 |
| Rudergesellschaft Wiking                   |   +0.0 |  0.59 |     8 |
| Ruderverband Schleswig-Holstein            |   +0.0 |  0.57 |    52 |
| SRR Ratsgymnasium Osnabrück                |   +0.0 |  0.53 |    93 |
| TRV Albert-Schweitzer-Schule Kassel        |   +0.0 |     – |     0 |
| WSV Düsseldorf Rudergesellschaft           |   +0.0 |  0.56 |    14 |
| Wilhelm-Staehle-Schule Neuenhaus           |   +0.0 |  0.53 |     9 |
| Baden-Württembergische RJ                  |   -0.5 |  0.47 |    12 |
| Bayerische RJ                              |   -0.5 |  0.46 |    14 |
| Bremer RC Hansa                            |   -0.5 |  0.48 |    32 |
| Hamburger RJ                               |   -0.5 |  0.47 |    16 |
| RJ Nordrhein-Westfalen                     |   -0.5 |  0.49 |    15 |
| RR Albert-Schweitzer-Schule Nienburg       |   -0.5 |  0.47 |   139 |
| RR Hermann-Billung-Gymnasium Celle         |   -0.5 |  0.48 |    16 |
| RR Schaumburgia Bückeburg                  |   -0.5 |  0.49 |    45 |
| Regatta-Verband Ems-Jade-Weser             |   -0.5 |  0.47 |    48 |
| Crefelder RC                               |   -1.0 |  0.42 |    43 |
| GTRV Lingen                                |   -1.0 |  0.38 |    16 |
| RC Germania Düsseldorf                     |   -1.0 |  0.44 |    44 |
| RV Schillerschule Hannover                 |   -1.0 |  0.42 |   124 |
| Schüler-Ruderverein Hannover               |   -1.0 |  0.39 |    26 |
| WSV Altwarmbüchen                          |   -1.0 |  0.41 |    68 |
| RV Cassel 2010                             |   -1.5 |  0.31 |    14 |

## Sources

- `bremen`: [119. Große Bremer Ruder-Regatta 2026 (Junioren A/B)](https://meldeportal.rudern.de/regattas/019afecf-52a1-71cf-9c1c-a10d925379ff/documents/019e2705-565a-73fe-9b05-02da38ed7f7d)
- `bremen`: [35. Bremer Jungen- und Mädchen-Regatta 2026 (Kinder races; same weekend/venue)](https://meldeportal.rudern.de/regattas/019bc13b-2391-7022-aa61-665e1cf9e613/documents/019e2288-29e9-7355-85bf-061d71200044)
- `drc`: [19. DRC ErgoCup Hannover 2025](https://www.drc1884.de/wp-content/uploads/2025/01/DRC-ErgoCup-2025_Gesamtergebnis_20250119.pdf)
- `drc`: [DRC ErgoCup Hannover 2024](https://www.drc1884.de/wp-content/uploads/2024/01/DRC-ErgoCup-2024_Gesamtergebnis.pdf)
- `hildesheim`: [Langstrecke Hildesheim (Hildesheimer RC) 15.11.2025](https://hildesheimerrc.de/wp-content/uploads/2025/11/Gesamtergebnis_LS_25.pdf)
- `jtfo`: [JtfO Landesentscheid Rudern Niedersachsen 2026](https://srvn.de/wp-content/uploads/2026/06/2026_JtfO_Ergebnis.pdf)
- `jtfo`: [JtfO Landesentscheid Rudern Niedersachsen 2025](https://srvn.de/wp-content/uploads/2025/07/2025_JtfO_Gesamtergebnis.pdf)
- `kassel`: [Schülerregatta Kassel 31.05.2023 (SRV Hessen) - entry list only](https://srvbhessen.de/wp-content/uploads/2023/05/Meldeergebnis-Final-fuer-OnlineVersion.pdf)
- `mindoor`: [10. [M]Indoorcup Minden 2025](https://www.besselrc.de/wp-content/uploads/2025/12/Gesamtergebnis2025.pdf)
- `mindoor`: [9. [M]Indoorcup Minden 2024](https://www.besselrc.de/wp-content/uploads/2024/12/Gesamtergebnis2024.pdf)
- `osnabrueck`: [31. Ergometerwettkampf SRR Ratsgymnasium + Osnabrücker RV 2026 (entry list)](https://rudern.ratsgymnasium-os.de/wp-content/uploads/2026/02/Meldeergebnis-ErgoWK-final.pdf)
- `osnabrueck`: [31. Ergometerwettkampf Osnabrück 2026 (results; names only, joined to entry list for clubs)](https://rudern.ratsgymnasium-os.de/wp-content/uploads/2026/03/Gesamtergebnis.pdf)
- `rvb`: [Endspurtregatta 2026 (RV Bismarckschule, Maschsee)](https://srvn.de/wp-content/uploads/2026/10/Gesamtergebnis-Endspurt-2026.pdf)
- `rvb`: [Endspurtregatta 2025](https://srvn.de/wp-content/uploads/2025/09/Gesamtergebnise-Endspurtregatta-2025.pdf)
- `rvh`: [RVH Herbstsprint 2026 (RV Humboldtschule, Maschsee)](https://srvn.de/wp-content/uploads/2026/10/Gesamtergebnis-Hermstsprint-2026.pdf)
- `rvh`: [RVH Herbstsprintregatta 2025](https://srvn.de/wp-content/uploads/2025/09/Gesamtergebnis-Herbstsprintregatat-2025.pdf)
- `schillerschule`: [Traditionelle Ruderregatta des RVS 2025](https://srvn.de/wp-content/uploads/2025/09/2025_RVS_Gesamtergebnis.pdf)
- `vr1`: [SRVN Verbandsregatta Sommer mit Schul-Finals 2026](https://srvn.de/wp-content/uploads/2026/06/2026_Sommer_Ergebnis.pdf)
- `vr2`: [SRVN Verbandsregatta Herbst 2026](https://srvn.de/wp-content/uploads/2026/09/2026_Herbst_Gesamtergebnis.pdf)
- `bw`: [57. Bundeswettbewerb Jungen und Mädchen 2026 - Langstrecke (ohne Abteilungen)](https://meldeportal.rudern.de/regattas/01907ed8-66f9-714b-8b39-d865bf41b5e4/documents/019f28d3-96ca-7284-b1d4-eb78aa0ae91a)
- `bw`: [57. Bundeswettbewerb 2026 - Länderpokal Endstand (context only)](https://meldeportal.rudern.de/regattas/01907ed8-66f9-714b-8b39-d865bf41b5e4/documents/019f3697-377b-7061-a867-e1838e2183ea)

## Gaps and substitutions

- Kassel: no result list for 2024–2026 is online; the 2023 entry list gives the entrants, their
  strength comes from other events.
- Regatta Schillerschule: the 2025 results (2026 not published); 1x-a-w (cancelled in 2025) and the
  second Verbandsregatta I 1x-a-w slot come from the Verbandsregatta Herbst 2026.
- Hildesheim: the 2025 Langstrecke; Hildesheim 2x-a-w and Bremen 4x-kinder-w have one guest only.
- Osnabrück: the 2026 results name rowers only; clubs were joined from the entry list. There is no B
  ergo four relay, so ergo4x-b uses the B single-ergo entrants.
- Bremen: Junioren from the 119. Große Bremer Ruder-Regatta 2026, Kinder from the Bremer Jungen- und
  Mädchen-Regatta of the same weekend (Kinder fours rest on few crews).
