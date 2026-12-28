import { RotateCcw } from "lucide-react";
import type { MurderScore } from "@/api/types.gen";
import { useGame } from "@/hooks/game";
import { MurderHistory, PersonRow, personName, WizardArt } from "@/components/murder";
import { Button } from "@/components/ui/button";
import { playerColor } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { fmtList, t, type UiKey } from "@/i18n";

const PARTS: { id: "rowersLeft" | "rightVotes" | "victims" | "escaped"; label: UiKey }[] = [
  { id: "rowersLeft", label: "mord.score.rowersLeft" },
  { id: "rightVotes", label: "mord.score.rightVotes" },
  { id: "victims", label: "mord.score.victims" },
  { id: "escaped", label: "mord.score.escaped" },
];

/** The end of "Mord auf der Wanderfahrt": the murderers, the winner and how the points add up. */
export function MordResult() {
  const { view, leave } = useGame();
  const { players } = view;
  const murder = view.phase.murder;
  if (!murder) return null;
  const scores = [...(murder.scores ?? [])].sort((a, b) => b.total - a.total);
  const winners = players.filter((p) => view.winners?.includes(p.id)).map((p) => p.name);

  return (
    <div className="flex flex-col gap-5">
      <section
        className={cn(
          "flex items-center gap-3 rounded-2xl border-2 border-ink p-4",
          murder.caught ? "bg-st-ereignis" : "bg-st-event",
        )}
      >
        <WizardArt className="size-20 shrink-0" />
        <div className="min-w-0">
          <h2 className="num text-3xl leading-none">{t("mord.winner", { names: fmtList(winners) })}</h2>
          <p className="mt-1 font-bold">{t(murder.caught ? "mord.caught" : "mord.escaped")}</p>
          <p className="text-sm font-semibold">
            {t("murder.murdererIs", { rower: fmtList(murder.murdererIds.map((id) => personName(players, id))) })}
          </p>
        </div>
      </section>

      <section>
        <h3 className="mb-2 num text-2xl leading-none">{t("mord.scoring")}</h3>
        <ol className="grid gap-2 md:grid-cols-2">
          {scores.map((s) => (
            <ScoreCard key={s.playerId} score={s} rank={1 + scores.filter((x) => x.total > s.total).length} />
          ))}
        </ol>
      </section>

      <section>
        <h3 className="mb-2 num text-2xl leading-none">{t("mord.people")}</h3>
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {players.map((pl) => (
            <ul key={pl.id} aria-label={pl.name} className="flex flex-col gap-1.5">
              {murder.people
                .filter((p) => p.playerId === pl.id)
                .map((p) => (
                  <li key={p.rowerId}>
                    <PersonRow person={p} players={players} isMurderer={murder.murdererIds.includes(p.rowerId)} />
                  </li>
                ))}
            </ul>
          ))}
        </div>
      </section>

      <MurderHistory murder={murder} players={players} />
      <Button size="lg" variant="lake" onClick={leave} className="self-center">
        <RotateCcw /> {t("mord.again")}
      </Button>
    </div>
  );
}

function ScoreCard({ score, rank }: { score: MurderScore; rank: number }) {
  const { view } = useGame();
  const player = view.players.find((p) => p.id === score.playerId);
  return (
    <li
      className={cn(
        "rounded-2xl border-2 border-ink bg-cream p-3",
        score.playerId === view.you && "ring-4 ring-ink/25",
      )}
    >
      <p className="flex items-center gap-2">
        <span className="num text-2xl leading-none">{rank}.</span>
        <span
          className="size-3 shrink-0 rounded-full border border-ink"
          style={{ background: playerColor(view.players, score.playerId) }}
        />
        <span className="min-w-0 flex-1 truncate font-bold">{player?.name}</span>
        <span className="num text-2xl leading-none">{t("mord.points", { n: score.total })}</span>
      </p>
      <dl className="mt-2 text-sm">
        {PARTS.filter((p) => score[p.id] > 0).map((p) => (
          <div key={p.id} className="flex justify-between gap-3">
            <dt>{t(p.label)}</dt>
            <dd className="font-bold tabular-nums">+{score[p.id]}</dd>
          </div>
        ))}
      </dl>
    </li>
  );
}
