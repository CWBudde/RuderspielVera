import { useState } from "react";
import { ArrowLeft, Dice5, Send } from "lucide-react";
import type { HoopThrows, MiniGameView, RowerView } from "@/api/types.gen";
import { useGame } from "@/hooks/game";
import { Art } from "@/components/Art";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { statLabel } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { ErgoMachine } from "@/screens/phases/ErgoMachine";
import { HoopsCourt } from "@/screens/phases/HoopsCourt";
import { rowerName } from "@/i18n/data";
import { t, tm, type UiKey } from "@/i18n";

type TextKey =
  | "howTo"
  | "back"
  | "simulate"
  | "done"
  | "tryOf"
  | "lastTry"
  | "success"
  | "fail"
  | "successes"
  | "rewards";

/** UI texts per mini game. */
const TEXT: Record<"hoops" | "ergo", Record<TextKey, UiKey>> = {
  hoops: {
    howTo: "hoops.howTo",
    back: "hoops.back",
    simulate: "hoops.simulate",
    done: "hoops.done",
    tryOf: "hoops.throwOf",
    lastTry: "hoops.lastThrow",
    success: "hoops.hit",
    fail: "hoops.miss",
    successes: "hoops.hits",
    rewards: "hoops.rewards",
  },
  ergo: {
    howTo: "ergo.howTo",
    back: "hoops.back",
    simulate: "ergo.simulate",
    done: "ergo.done",
    tryOf: "ergo.strokeOf",
    lastTry: "ergo.lastStroke",
    success: "ergo.good",
    fail: "ergo.bad",
    successes: "ergo.goods",
    rewards: "ergo.rewards",
  },
};

/**
 * A selection mini game (Korbwurf or Ergo-Sprint): every rower makes game.tries tries, one rower
 * after the other. `shots` are all results so far in that order. onRelease must save the results
 * right away: the try counts even if the page is reloaded before its animation ends.
 */
export function MiniGamePlay({
  rowers,
  game,
  shots,
  onRelease,
  onLanded,
  onBack,
}: {
  rowers: RowerView[];
  game: MiniGameView;
  shots: boolean[];
  onRelease: (shots: boolean[]) => void;
  onLanded: (shots: boolean[]) => void;
  onBack: () => void;
}) {
  const { view, submit, submitting } = useGame();
  const [flying, setFlying] = useState(false);
  const text = TEXT[game.game === "ergo" ? "ergo" : "hoops"];
  const tries = game.tries;
  const total = rowers.length * tries;
  const done = shots.length >= total;
  const current = done ? undefined : rowers[Math.floor(shots.length / tries)];
  const shotsOf = (i: number) => shots.slice(i * tries, (i + 1) * tries);
  const hitsOf = (i: number) => shotsOf(i).filter(Boolean).length;
  const last = shots.at(-1);

  const release = (hit: boolean) => {
    setFlying(true);
    onRelease([...shots, hit]);
  };
  const land = (hit: boolean) => {
    setFlying(false);
    onLanded([...shots, hit]);
  };

  const send = () => {
    const throws: HoopThrows[] = rowers
      .map((r, i) => ({ rowerId: r.id, thrown: shotsOf(i).length, hits: hitsOf(i) }))
      .filter((x) => x.thrown > 0);
    submit({ rowerIds: rowers.map((r) => r.id), throws });
  };

  return (
    <PhaseFrame
      title={tm(view.phase.title)}
      prompt={done ? t(text.done) : t(text.howTo)}
      footer={
        <div className="flex items-center gap-2">
          {shots.length === 0 && (
            <Button
              variant="outline"
              size="icon"
              className="size-12"
              onClick={onBack}
              disabled={flying || submitting}
              aria-label={t(text.back)}
            >
              <ArrowLeft />
            </Button>
          )}
          <Button
            size="lg"
            variant={done ? "default" : "outline"}
            className="min-w-0 flex-1 px-3"
            onClick={send}
            disabled={flying || submitting}
          >
            {done ? <Send /> : <Dice5 />} {done ? t("common.confirm") : t(text.simulate)}
          </Button>
        </div>
      }
    >
      <div className="grid gap-3 lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
        {current && (
          <section>
            <div className="mb-2 flex items-center gap-2">
              <div className="size-12 shrink-0 overflow-hidden rounded-lg border-2 border-ink">
                <Art artKey={current.artKey} cardId={current.id} label={current.name} thumb />
              </div>
              <div className="min-w-0 flex-1">
                <p className="truncate num text-2xl leading-none text-navy">{rowerName(current)}</p>
                <p className="text-sm font-semibold">
                  {statLabel("kraft")} {current.stats.kraft ?? 0}
                  {game.game !== "ergo" && ` · ${statLabel("technik")} ${current.stats.technik ?? 0}`} ·{" "}
                  {t(text.tryOf, { n: (shots.length % tries) + 1, total: tries })}
                </p>
              </div>
            </div>
            {game.game === "ergo" ? (
              <ErgoMachine
                key={current.id}
                kraft={current.stats.kraft ?? 0}
                strokes={shotsOf(rowers.indexOf(current))}
                disabled={submitting}
                onRelease={release}
                onLanded={land}
              />
            ) : (
              <HoopsCourt
                age={current.age}
                kraft={current.stats.kraft ?? 0}
                technik={current.stats.technik ?? 0}
                throwIndex={shots.length % tries}
                disabled={submitting}
                onRelease={release}
                onLanded={land}
              />
            )}
          </section>
        )}
        <section>
          <p className="mb-2 min-h-6 font-bold" role="status">
            {last !== undefined && !flying && (
              <span key={shots.length} className={last ? "text-leaf" : "text-destructive"}>
                {t(text.lastTry, { n: shots.length, result: last ? t(text.success) : t(text.fail) })}
              </span>
            )}
          </p>
          <ul className="flex flex-col gap-1.5">
            {rowers.map((r, i) => {
              const mine = shotsOf(i);
              return (
                <li
                  key={r.id}
                  className={cn(
                    "flex min-h-10 items-center gap-2 rounded-xl border-2 border-ink bg-cream px-3",
                    r === current && "bg-st-training",
                  )}
                >
                  <span className="min-w-0 flex-1 truncate font-bold">{rowerName(r)}</span>
                  <span className="flex gap-1" role="img" aria-label={t(text.successes, { hits: hitsOf(i) })}>
                    {Array.from({ length: tries }, (_, k) => (
                      <span
                        key={k}
                        className={cn(
                          "grid size-5 place-items-center rounded-full border-2 border-ink text-xs leading-none font-bold",
                          mine[k] === undefined ? "bg-white" : mine[k] ? "bg-leaf text-white" : "bg-st-setup",
                        )}
                      >
                        {mine[k] === undefined ? "" : mine[k] ? "✓" : "×"}
                      </span>
                    ))}
                  </span>
                  <span className="w-10 text-right num text-xl" title={statLabel("motivation")}>
                    {mine.length > 0 ? `+${game.rewards[hitsOf(i)]}` : "–"}
                  </span>
                </li>
              );
            })}
          </ul>
          <p className="mt-2 text-sm text-ink/75">{t(text.rewards, { rewards: game.rewards.join(" / ") })}</p>
        </section>
      </div>
    </PhaseFrame>
  );
}
