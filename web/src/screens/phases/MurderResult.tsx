import { ArrowRight } from "lucide-react";
import { useGame } from "@/hooks/game";
import { MurderHistory, PersonRow, WizardArt } from "@/components/murder";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { statLabel } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { t, tm } from "@/i18n";

/** The Mörderspiel is over: who it was and the Motivation of every rower. */
export function MurderResult() {
  const { view, submit, submitting } = useGame();
  const murder = view.phase.murder;
  if (!murder) return null;
  return (
    <PhaseFrame
      title={tm(view.phase.title)}
      footer={
        <Button size="lg" className="w-full" onClick={() => submit({})} disabled={submitting}>
          {t("common.continue")} <ArrowRight />
        </Button>
      }
    >
      <p
        className={cn(
          "flex items-center gap-3 rounded-2xl border-2 border-ink p-3 text-lg font-bold",
          murder.caught ? "bg-st-ereignis" : "bg-st-event",
        )}
      >
        <WizardArt className="size-16 shrink-0" /> {tm(view.phase.prompt)}
      </p>
      <h3 className="mt-4 num text-xl">{t("murder.rewards")}</h3>
      <div className="mt-1 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {view.players.map((pl) => (
          <ul key={pl.id} aria-label={pl.name} className="flex flex-col gap-1.5">
            {murder.people
              .filter((p) => p.playerId === pl.id)
              .map((p) => (
                <li key={p.rowerId}>
                  <PersonRow
                    person={p}
                    players={view.players}
                    isMurderer={murder.murdererIds.includes(p.rowerId)}
                    right={
                      <span className="num text-2xl text-leaf" title={statLabel("motivation")}>
                        +{p.reward ?? 0}
                      </span>
                    }
                  />
                </li>
              ))}
          </ul>
        ))}
      </div>
      <MurderHistory murder={murder} players={view.players} />
    </PhaseFrame>
  );
}
