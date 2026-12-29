import { useState } from "react";
import { Gavel } from "lucide-react";
import { useGame } from "@/hooks/game";
import {
  ClothesPeg,
  MurderHistory,
  personName,
  PersonRow,
  placeLabel,
  placeOf,
  VictimNews,
  WizardArt,
} from "@/components/murder";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { t, tm } from "@/i18n";

/** Mörderspiel in the evening: who was where, who saw the clothes peg, and one accusation. */
export function MurderVotePhase() {
  const { view, you, submit, submitting } = useGame();
  const { phase, players } = view;
  const [accused, setAccused] = useState<string | null>(null);
  const murder = phase.murder;
  if (!murder) return null;
  const today = murder.history.at(-1);
  const name = (id: string | undefined) => personName(players, id);
  // Only the owner of a murderer is reminded who it is; exposed murderers are in the history.
  const isMurdererOwner = murder.people.some((p) => p.playerId === you.id && murder.murdererIds.includes(p.rowerId));
  const allOut = !murder.people.some((p) => p.playerId === you.id && !p.out);

  return (
    <PhaseFrame
      title={tm(phase.title)}
      footer={
        <div className="flex items-center gap-2">
          <p className="min-w-0 flex-1 truncate pl-1 font-bold" aria-live="polite">
            {accused ? name(accused) : t("murder.pickOne")}
          </p>
          <Button size="lg" onClick={() => submit({ accusedId: accused ?? "" })} disabled={!accused || submitting}>
            <Gavel /> {t("murder.accuseButton")}
          </Button>
        </div>
      }
    >
      <VictimNews day={today} players={players} />
      {isMurdererOwner && (
        <p className="mt-2 flex items-center gap-2 text-sm font-semibold">
          <WizardArt className="size-6" /> {t("murder.murdererIs", { rower: murder.murdererIds.map(name).join(", ") })}
        </p>
      )}
      {allOut && <p className="mt-2 text-sm font-semibold">{t("murder.allOut")}</p>}

      <h3 className="mt-4 num text-xl">{t("murder.whoWhere")}</h3>
      <p className="text-sm text-ink/75">{tm(phase.prompt)}</p>
      <div
        role="radiogroup"
        aria-label={t("murder.accuse")}
        className={cn("mt-1 grid gap-3 md:grid-cols-2", murder.places.length > 2 && "xl:grid-cols-3")}
      >
        {murder.places.map((pl) => {
          const here = murder.people.filter((p) => placeOf(today, p.rowerId) === pl);
          return (
            <section key={pl} className="rounded-2xl border-2 border-ink bg-white/60 p-2">
              <h4 className="mb-1.5 font-display text-lg font-bold">{placeLabel(pl)}</h4>
              {here.length === 0 && <p className="text-sm">{t("murder.nobody")}</p>}
              <ul className="flex flex-col gap-1.5">
                {here.map((p) => {
                  const on = accused === p.rowerId;
                  return (
                    <li key={p.rowerId}>
                      <button
                        type="button"
                        role="radio"
                        aria-checked={on}
                        disabled={!!p.out}
                        onClick={() => setAccused(p.rowerId)}
                        className="w-full rounded-xl disabled:opacity-60"
                      >
                        <PersonRow
                          person={p}
                          players={players}
                          isMurderer={murder.murdererIds.includes(p.rowerId)}
                          className={cn(on && "bg-st-training ring-4 ring-ink/80", p.out && "bg-muted")}
                          right={p.out === "clip" ? <ClothesPeg className="size-6 shrink-0" /> : undefined}
                        />
                      </button>
                    </li>
                  );
                })}
              </ul>
            </section>
          );
        })}
      </div>
      <MurderHistory murder={murder} players={players} skipLast />
    </PhaseFrame>
  );
}
