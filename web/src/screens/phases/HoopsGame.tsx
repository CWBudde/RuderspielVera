import { useState } from "react";
import { ArrowLeft, Dice5, Send } from "lucide-react";
import type { HoopsView, HoopThrows, RowerView } from "@/api/types.gen";
import { useGame } from "@/hooks/game";
import { Art } from "@/components/Art";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { statLabel } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { HoopsCourt } from "@/screens/phases/HoopsCourt";
import { rowerName } from "@/i18n/data";
import { t, tm } from "@/i18n";

/**
 * Korbwurf: every rower throws hoops.throws times, one rower after the other. `shots` are all
 * results so far in that order. onRelease must save the results right away: the throw counts even
 * if the page is reloaded during the flight.
 */
export function HoopsGame({
  rowers,
  hoops,
  shots,
  onRelease,
  onLanded,
  onBack,
}: {
  rowers: RowerView[];
  hoops: HoopsView;
  shots: boolean[];
  onRelease: (shots: boolean[]) => void;
  onLanded: (shots: boolean[]) => void;
  onBack: () => void;
}) {
  const { view, submit, submitting } = useGame();
  const [flying, setFlying] = useState(false);
  const total = rowers.length * hoops.throws;
  const done = shots.length >= total;
  const current = done ? undefined : rowers[Math.floor(shots.length / hoops.throws)];
  const shotsOf = (i: number) => shots.slice(i * hoops.throws, (i + 1) * hoops.throws);
  const hitsOf = (i: number) => shotsOf(i).filter(Boolean).length;
  const last = shots.at(-1);

  const send = () => {
    const throws: HoopThrows[] = rowers
      .map((r, i) => ({ rowerId: r.id, thrown: shotsOf(i).length, hits: hitsOf(i) }))
      .filter((x) => x.thrown > 0);
    submit({ rowerIds: rowers.map((r) => r.id), throws });
  };

  return (
    <PhaseFrame
      title={tm(view.phase.title)}
      prompt={done ? t("hoops.done") : t("hoops.howTo")}
      footer={
        <div className="flex items-center gap-2">
          {shots.length === 0 && (
            <Button
              variant="outline"
              size="icon"
              className="size-12"
              onClick={onBack}
              disabled={flying || submitting}
              aria-label={t("hoops.back")}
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
            {done ? <Send /> : <Dice5 />} {done ? t("common.confirm") : t("hoops.simulate")}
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
                  {statLabel("kraft")} {current.stats.kraft ?? 0} · {statLabel("technik")} {current.stats.technik ?? 0}{" "}
                  · {t("hoops.throwOf", { n: (shots.length % hoops.throws) + 1, total: hoops.throws })}
                </p>
              </div>
            </div>
            <HoopsCourt
              age={current.age}
              kraft={current.stats.kraft ?? 0}
              technik={current.stats.technik ?? 0}
              throwIndex={shots.length % hoops.throws}
              disabled={submitting}
              onRelease={(hit) => {
                setFlying(true);
                onRelease([...shots, hit]);
              }}
              onLanded={(hit) => {
                setFlying(false);
                onLanded([...shots, hit]);
              }}
            />
          </section>
        )}
        <section>
          <p className="mb-2 min-h-6 font-bold" role="status">
            {last !== undefined && !flying && (
              <span key={shots.length} className={last ? "text-leaf" : "text-destructive"}>
                {t("hoops.lastThrow", { n: shots.length, result: last ? t("hoops.hit") : t("hoops.miss") })}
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
                  <span className="flex gap-1" role="img" aria-label={t("hoops.hits", { hits: hitsOf(i) })}>
                    {Array.from({ length: hoops.throws }, (_, k) => (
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
                    {mine.length > 0 ? `+${hoops.rewards[hitsOf(i)]}` : "–"}
                  </span>
                </li>
              );
            })}
          </ul>
          <p className="mt-2 text-sm text-ink/75">{t("hoops.rewards", { rewards: hoops.rewards.join(" / ") })}</p>
        </section>
      </div>
    </PhaseFrame>
  );
}
