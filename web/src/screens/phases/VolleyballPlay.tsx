import { useState } from "react";
import { Dice5, Send } from "lucide-react";
import type { MiniGameView, RowerView } from "@/api/types.gen";
import { useGame } from "@/hooks/game";
import { Art } from "@/components/Art";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { statLabel } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { rotation, type Outcome } from "@/lib/volleyball";
import { VolleyballCourt, type CourtPlayer } from "@/screens/phases/VolleyballCourt";
import { rowerName } from "@/i18n/data";
import { t, tm } from "@/i18n";

const OUTCOME_TEXT: Record<
  Outcome,
  "volleyball.kill" | "volleyball.hostError" | "volleyball.dropped" | "volleyball.net" | "volleyball.out"
> = {
  kill: "volleyball.kill",
  hostError: "volleyball.hostError",
  dropped: "volleyball.dropped",
  net: "volleyball.net",
  out: "volleyball.out",
};

function courtPlayer(r: RowerView): CourtPlayer {
  return {
    name: rowerName(r).split(" ")[0],
    speed: r.stats.geschwindigkeit ?? 0,
    technik: r.stats.technik ?? 0,
    kraft: r.stats.kraft ?? 0,
  };
}

/**
 * The volleyball game after the Kassel camp: the camp team plays game.tries rallies against the
 * hosts. `rallies` are the results so far. onRelease must save them right away: the rally counts
 * even if the page is reloaded before the pause after it ends.
 */
export function VolleyballPlay({
  team,
  game,
  rallies,
  onRelease,
  onLanded,
}: {
  team: RowerView[];
  game: MiniGameView;
  rallies: boolean[];
  onRelease: (rallies: boolean[]) => void;
  onLanded: (rallies: boolean[]) => void;
}) {
  const { view, submit, submitting } = useGame();
  const [live, setLive] = useState(false);
  const [lastOutcome, setLastOutcome] = useState<Outcome | null>(null);
  const total = game.tries;
  const done = rallies.length >= total;
  const won = rallies.filter(Boolean).length;
  const lost = rallies.length - won;
  const rot = rotation(rallies.length, team.length);
  const receiver = team[rot.receiver];
  const attacker = team[rot.attacker];
  const last = rallies.at(-1);

  const release = (w: boolean, outcome: Outcome) => {
    setLive(true);
    setLastOutcome(outcome);
    onRelease([...rallies, w]);
  };
  const land = (w: boolean) => {
    setLive(false);
    onLanded([...rallies, w]);
  };

  const send = () => submit({ rowerIds: team.map((r) => r.id), rallies: { played: rallies.length, won } });

  return (
    <PhaseFrame
      title={tm(view.phase.title)}
      prompt={done ? t("volleyball.done") : t("volleyball.howTo")}
      footer={
        <div className="flex items-center gap-2">
          <Button
            size="lg"
            variant={done ? "default" : "outline"}
            className="min-w-0 flex-1 px-3"
            onClick={send}
            disabled={live || submitting}
          >
            {done ? <Send /> : <Dice5 />} {done ? t("common.confirm") : t("volleyball.simulate")}
          </Button>
        </div>
      }
    >
      <div className="grid gap-3 lg:grid-cols-[minmax(0,30rem)_minmax(0,1fr)]">
        <section>
          <div className="mb-2 flex items-center justify-between gap-2">
            <p className="font-semibold">
              {t("volleyball.rallyOf", { n: Math.min(rallies.length + 1, total), total })}
            </p>
            <p className="num text-3xl leading-none" aria-label={t("volleyball.score", { won, lost })}>
              <span className="text-navy">{won}</span>
              <span className="px-1 text-ink/50">:</span>
              <span className="text-destructive">{lost}</span>
            </p>
          </div>
          {!done && receiver && attacker && (
            <VolleyballCourt
              key={rallies.length}
              receiver={courtPlayer(receiver)}
              attacker={courtPlayer(attacker)}
              disabled={submitting}
              onRelease={release}
              onLanded={land}
            />
          )}
          <p className="mt-2 min-h-6 font-bold" role="status">
            {last !== undefined && lastOutcome && (
              <span key={rallies.length} className={last ? "text-leaf" : "text-destructive"}>
                {t(OUTCOME_TEXT[lastOutcome])}
              </span>
            )}
          </p>
        </section>
        <section>
          <ul className="flex flex-col gap-1.5">
            {team.map((r) => (
              <li
                key={r.id}
                className={cn(
                  "flex min-h-10 items-center gap-2 rounded-xl border-2 border-ink bg-cream px-2",
                  !done && (r === receiver || r === attacker) && "bg-st-training",
                )}
              >
                <div className="size-8 shrink-0 overflow-hidden rounded-md border-2 border-ink">
                  <Art artKey={r.artKey} cardId={r.id} label={r.name} thumb />
                </div>
                <span className="min-w-0 flex-1 truncate font-bold">{rowerName(r)}</span>
                {!done && r === receiver && <span className="text-xs font-bold">{t("volleyball.receiver")}</span>}
                {!done && r === attacker && <span className="text-xs font-bold">{t("volleyball.attacker")}</span>}
                <span className="text-xs text-ink/75">
                  {statLabel("geschwindigkeit")} {r.stats.geschwindigkeit ?? 0} · {statLabel("technik")}{" "}
                  {r.stats.technik ?? 0} · {statLabel("kraft")} {r.stats.kraft ?? 0}
                </span>
              </li>
            ))}
          </ul>
          <div className="mt-3 flex gap-1" role="img" aria-label={t("volleyball.score", { won, lost })}>
            {Array.from({ length: total }, (_, k) => (
              <span
                key={k}
                className={cn(
                  "grid size-6 place-items-center rounded-full border-2 border-ink text-xs leading-none font-bold",
                  rallies[k] === undefined ? "bg-white" : rallies[k] ? "bg-leaf text-white" : "bg-st-setup",
                )}
              >
                {rallies[k] === undefined ? "" : rallies[k] ? "✓" : "×"}
              </span>
            ))}
            <span className="ml-auto num text-xl" title={statLabel("motivation")}>
              +{game.rewards[won]}
            </span>
          </div>
          <p className="mt-2 text-sm text-ink/75">{t("volleyball.rewards", { rewards: game.rewards.join(" / ") })}</p>
        </section>
      </div>
    </PhaseFrame>
  );
}
