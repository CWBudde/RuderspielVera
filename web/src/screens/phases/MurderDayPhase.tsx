import { useState } from "react";
import { Anchor, ArrowRight, Flame, IceCreamCone, Send, Tent, Waves } from "lucide-react";
import { useGame } from "@/hooks/game";
import {
  ClothesPeg,
  findRower,
  MurderHistory,
  ownMurderer,
  personName,
  PersonRow,
  placeLabel,
  WizardArt,
} from "@/components/murder";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { Art } from "@/components/Art";
import { readStorage, writeStorage } from "@/lib/storage";
import { cn } from "@/lib/utils";
import { rowerName } from "@/i18n/data";
import { t, tm } from "@/i18n";

const SEEN_KEY = "ruderspiel.murderCards";

const PLACE_ICON: Record<string, typeof Tent> = {
  zelt: Tent,
  badestelle: Waves,
  bootssteg: Anchor,
  lagerfeuer: Flame,
  eisdiele: IceCreamCone,
};

/** Mörderspiel by day: on the first day turn the own cards over, then send every rower to a place. */
export function MurderDayPhase() {
  const { view, you, submit, submitting } = useGame();
  const { phase, players } = view;
  const murder = phase.murder;
  const seenId = `${view.gameId}/${view.you}/${phase.id}`;
  const [seen, setSeen] = useState((murder?.day ?? 1) > 1 || readStorage(SEEN_KEY) === seenId);
  const [places, setPlaces] = useState<Record<string, string>>({});
  const [clip, setClip] = useState(false);
  if (!murder) return null;

  if (!seen) {
    return (
      <DrawCards
        onDone={() => {
          writeStorage(SEEN_KEY, seenId);
          setSeen(true);
        }}
      />
    );
  }

  const mine = murder.people.filter((p) => p.playerId === you.id && !p.out);
  const murderer = ownMurderer(murder, you.id);
  const accomplices = murder.people.filter((p) => murder.murdererIds.includes(p.rowerId) && p.playerId !== you.id);
  const placed = mine.filter((p) => places[p.rowerId]).length;
  const send = () =>
    submit({
      places: mine.map((p) => ({ rowerId: p.rowerId, place: places[p.rowerId] })),
      ...(murderer && clip ? { showClip: true } : {}),
    });

  return (
    <PhaseFrame
      title={tm(phase.title)}
      prompt={tm(phase.prompt)}
      footer={
        <div className="flex items-center gap-2">
          <p className="min-w-0 flex-1 pl-1 text-sm font-semibold" aria-live="polite">
            {t("murder.placed", { n: placed, total: mine.length })}
          </p>
          <Button size="lg" onClick={send} disabled={placed !== mine.length || submitting}>
            <Send /> {t("common.confirm")}
          </Button>
        </div>
      }
    >
      <ul className="grid gap-2 lg:grid-cols-2">
        {mine.map((p) => (
          <li key={p.rowerId} className="rounded-2xl border-2 border-ink bg-white p-1.5">
            <PersonRow
              person={p}
              players={players}
              isMurderer={murder.murdererIds.includes(p.rowerId)}
              className="border-0 bg-transparent"
            />
            <div
              role="radiogroup"
              aria-label={t("murder.placeAria", { rower: personName(players, p.rowerId) })}
              className={cn("mt-1 grid grid-cols-2 gap-1.5", murder.places.length > 2 && "sm:grid-cols-3")}
            >
              {murder.places.map((pl) => {
                const Icon = PLACE_ICON[pl] ?? Tent;
                const on = places[p.rowerId] === pl;
                return (
                  <button
                    key={pl}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    onClick={() => setPlaces((all) => ({ ...all, [p.rowerId]: pl }))}
                    className={cn(
                      "flex min-h-11 items-center justify-center gap-1.5 rounded-xl border-2 border-ink px-2 font-bold",
                      on ? "bg-navy text-white" : "bg-cream hover:bg-accent",
                    )}
                  >
                    <Icon className="size-4 shrink-0" /> {placeLabel(pl)}
                  </button>
                );
              })}
            </div>
          </li>
        ))}
      </ul>
      {murderer && accomplices.length > 0 && (
        <p className="mt-3 flex items-center gap-2 font-semibold">
          <WizardArt className="size-6 shrink-0" />
          {t("murder.accomplice", { rower: accomplices.map((p) => personName(players, p.rowerId)).join(", ") })}
        </p>
      )}
      {murderer && view.mode !== "mord" && (
        <label className="mt-3 flex cursor-pointer items-center gap-3 rounded-2xl border-2 border-ink bg-st-ereignis p-3">
          <input
            type="checkbox"
            checked={clip}
            onChange={(e) => setClip(e.target.checked)}
            className="size-6 shrink-0 accent-[var(--navy)]"
          />
          <ClothesPeg className="size-9 shrink-0" />
          <span>
            <span className="block font-bold">{t("murder.showClip")}</span>
            <span className="block text-sm">{t("murder.showClipHint")}</span>
          </span>
        </label>
      )}
      <MurderHistory murder={murder} players={players} />
    </PhaseFrame>
  );
}

/** Everybody draws a card: the own cards lie face down until the player turns them over. */
function DrawCards({ onDone }: { onDone: () => void }) {
  const { view, you } = useGame();
  const [open, setOpen] = useState(false);
  const murder = view.phase.murder;
  if (!murder) return null;
  const mine = murder.people.filter((p) => p.playerId === you.id);
  const murderer = ownMurderer(murder, you.id);
  return (
    <PhaseFrame
      title={t(open ? "murder.cardsOpen" : "murder.cardsTitle")}
      prompt={open ? undefined : t("murder.cardsHint")}
      footer={
        <Button size="lg" className="w-full" onClick={open ? onDone : () => setOpen(true)}>
          {open ? t("murder.toCamp") : t("murder.reveal")} <ArrowRight />
        </Button>
      }
    >
      <ul className="grid grid-cols-3 gap-2 sm:grid-cols-5">
        {mine.map((p) => {
          const r = findRower(view.players, p.rowerId);
          const wizard = murder.murdererIds.includes(p.rowerId);
          return (
            <li key={p.rowerId} className="text-center">
              <div
                className={cn(
                  "grid aspect-[3/4] place-items-center overflow-hidden rounded-2xl border-2 border-ink p-2",
                  !open ? "bg-navy" : wizard ? "bg-st-ereignis" : "bg-cream",
                )}
              >
                {!open ? (
                  <span className="num text-5xl text-white/80">?</span>
                ) : wizard ? (
                  <span>
                    <WizardArt className="mx-auto w-full max-w-24" />
                    <span className="text-sm font-bold">{t("murder.wizard")}</span>
                  </span>
                ) : (
                  <span className="w-full">
                    <span className="mx-auto block aspect-square w-3/4 overflow-hidden rounded-full border-2 border-ink">
                      {r && <Art artKey={r.artKey} cardId={r.id} label={r.name} alt="" thumb />}
                    </span>
                    <span className="mt-1 block text-sm font-bold">{t("murder.harmless")}</span>
                  </span>
                )}
              </div>
              <p className="mt-1 truncate font-bold">{r && rowerName(r)}</p>
            </li>
          );
        })}
      </ul>
      <p className="mt-3 min-h-12 font-semibold" role="status">
        {open &&
          (murderer
            ? t("murder.youHaveIt", { rower: personName(view.players, murderer.rowerId) })
            : t("murder.youAreInnocent"))}
      </p>
    </PhaseFrame>
  );
}
