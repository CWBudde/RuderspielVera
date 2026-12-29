import type { ReactNode } from "react";
import type { MurderDay, MurderPerson, MurderView, PlayerSummary, RowerView } from "@/api/types.gen";
import { Art } from "@/components/Art";
import { playerColor } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { t, tk } from "@/i18n";
import { rowerName } from "@/i18n/data";

/** Name of a place on the tour ("Zeltplatz"). */
export function placeLabel(place: string | undefined): string {
  return place ? tk(`murder.place.${place}`) : "";
}

/** The rower card of a person on the tour; rowers of all players are public. */
export function findRower(players: PlayerSummary[], rowerId: string | undefined): RowerView | undefined {
  return players.flatMap((p) => p.rowers).find((r) => r.id === rowerId);
}

export function personName(players: PlayerSummary[], rowerId: string | undefined): string {
  const r = findRower(players, rowerId);
  return r ? rowerName(r) : "";
}

export function placeOf(day: MurderDay | undefined, rowerId: string): string | undefined {
  return day?.places.find((p) => p.rowerId === rowerId)?.place;
}

/** The own rower who is a murderer and still in. */
export function ownMurderer(murder: MurderView, you: string): MurderPerson | undefined {
  return murder.people.find((p) => p.playerId === you && !p.out && murder.murdererIds.includes(p.rowerId));
}

/** The green wizard of the murder card. */
export function WizardArt({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <path d="M12 62c1-15 8-24 20-24s19 9 20 24z" fill="#4f8f32" stroke="var(--ink)" strokeWidth="2.5" />
      <circle cx="32" cy="31" r="10" fill="#f2c8a4" stroke="var(--ink)" strokeWidth="2.5" />
      <path d="M22 33c1 14 5 22 10 25 5-3 9-11 10-25-6 5-14 5-20 0z" fill="#fff" stroke="var(--ink)" strokeWidth="2" />
      <path d="M14 27C24 22 40 22 50 27 44 20 41 12 37 3 28 9 23 17 14 27z" fill="#6fb04a" />
      <path
        d="M14 27C24 22 40 22 50 27 44 20 41 12 37 3 28 9 23 17 14 27z"
        fill="none"
        stroke="var(--ink)"
        strokeWidth="2.5"
        strokeLinejoin="round"
      />
      <path d="M33 11l1.4 2.9 3.1.4-2.3 2.2.6 3.1-2.8-1.5-2.8 1.5.6-3.1-2.3-2.2 3.1-.4z" fill="var(--sun)" />
      <circle cx="28.5" cy="30" r="1.6" fill="var(--ink)" />
      <circle cx="35.5" cy="30" r="1.6" fill="var(--ink)" />
    </svg>
  );
}

/** A wooden clothes peg. */
export function ClothesPeg({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden>
      <g stroke="var(--ink)" strokeWidth="1.8" strokeLinejoin="round">
        <path d="M8 2h6l1 12-1 16h-3L8 15z" fill="#e2b55c" />
        <path d="M24 2h-6l-1 12 1 16h3l3-15z" fill="#d29b4a" />
        <path d="M7 11h18v4H7z" fill="#b8c2cc" />
      </g>
    </svg>
  );
}

/** Small portrait with the owner's colour as a frame. */
export function PersonThumb({
  rower,
  players,
  ownerId,
  className,
}: {
  rower: RowerView | undefined;
  players: PlayerSummary[];
  ownerId: string;
  className?: string;
}) {
  return (
    <span
      className={cn("block size-10 shrink-0 overflow-hidden rounded-lg border-[3px]", className)}
      style={{ borderColor: playerColor(players, ownerId) }}
    >
      {rower && <Art artKey={rower.artKey} cardId={rower.id} label={rower.name} alt="" thumb />}
    </span>
  );
}

/** One person: portrait, name, owner, how they went out, and whatever the screen adds on the right. */
export function PersonRow({
  person,
  players,
  isMurderer,
  className,
  right,
}: {
  person: MurderPerson;
  players: PlayerSummary[];
  isMurderer?: boolean;
  className?: string;
  right?: ReactNode;
}) {
  const rower = findRower(players, person.rowerId);
  const owner = players.find((p) => p.id === person.playerId);
  return (
    <span
      className={cn(
        "flex min-h-12 w-full items-center gap-2 rounded-xl border-2 border-ink bg-cream p-1 pr-2 text-left",
        className,
      )}
    >
      <PersonThumb rower={rower} players={players} ownerId={person.playerId} />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1">
          <span className={cn("truncate num text-lg leading-tight text-navy", person.out && "line-through")}>
            {rower ? rowerName(rower) : person.rowerId}
          </span>
          {isMurderer && <WizardArt className="size-5 shrink-0" />}
          {isMurderer && <span className="sr-only">{t("murder.wizard")}</span>}
        </span>
        <span className="block truncate text-xs text-ink/75">
          {owner?.name}
          {person.out && ` · ${tk(`murder.out.${person.out}`)}`}
        </span>
      </span>
      {right}
    </span>
  );
}

/** Who saw a clothes peg on this day, and where. */
export function victimText(day: MurderDay | undefined, players: PlayerSummary[]): string {
  if (!day || day.victimIds.length === 0) return t("murder.noVictim");
  return day.victimIds
    .map((id) => t("murder.victim", { rower: personName(players, id), place: placeLabel(placeOf(day, id)) }))
    .join(" ");
}

/** The news of the evening, the same for everybody. */
export function VictimNews({ day, players }: { day: MurderDay | undefined; players: PlayerSummary[] }) {
  return (
    <p className="flex items-center gap-3 rounded-2xl border-2 border-ink bg-st-event p-3 font-bold">
      <ClothesPeg className="size-9 shrink-0" />
      {victimText(day, players)}
    </p>
  );
}

/** What happened on the days so far, newest first. `skipLast` leaves out today. */
export function MurderHistory({
  murder,
  players,
  skipLast,
}: {
  murder: MurderView;
  players: PlayerSummary[];
  skipLast?: boolean;
}) {
  const days = (skipLast ? murder.history.slice(0, -1) : murder.history).toReversed();
  if (days.length === 0) return null;
  const name = (id: string) => personName(players, id);
  return (
    <section className="mt-4">
      <h3 className="num text-xl">{t("murder.history")}</h3>
      <ul className="mt-1 flex flex-col gap-2">
        {days.map((d) => (
          <li key={d.day}>
            <details className="rounded-xl border-2 border-ink bg-cream px-3 py-2 text-sm">
              <summary className="min-h-6 cursor-pointer">
                <strong>{t("murder.day", { day: d.day })}:</strong> {victimText(d, players)}{" "}
                {d.votes.length > 0 &&
                  (d.exposed.length > 0
                    ? d.exposed
                        .map((id) =>
                          t(murder.murdererIds.includes(id) ? "murder.exposedWizard" : "murder.exposed", {
                            rower: name(id),
                          }),
                        )
                        .join(" ")
                    : t("murder.nobodyExposed"))}
              </summary>
              <dl className="mt-2 flex flex-col gap-1">
                {murder.places.map((pl) => (
                  <div key={pl}>
                    <dt className="inline font-bold">{placeLabel(pl)}: </dt>
                    <dd className="inline">
                      {d.places
                        .filter((x) => x.place === pl)
                        .map((x) => name(x.rowerId))
                        .join(", ") || t("murder.nobody")}
                    </dd>
                  </div>
                ))}
              </dl>
              {d.votes.length > 0 && (
                <ul className="mt-2" aria-label={t("murder.votes")}>
                  {d.votes.map((v) => (
                    <li key={v.playerId}>
                      {t("murder.vote", {
                        player: players.find((p) => p.id === v.playerId)?.name ?? "",
                        rower: name(v.accusedId),
                      })}
                    </li>
                  ))}
                </ul>
              )}
            </details>
          </li>
        ))}
      </ul>
    </section>
  );
}
