import { useMemo, useState } from "react";
import { ChevronDown, Minus, Plus, RotateCcw, Send, Wand2 } from "lucide-react";
import type { RowerView, Stat, TrainingAlloc } from "@/api/types.gen";
import { useFinishTurn, useGame, useSuggestion } from "@/hooks/game";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Art } from "@/components/Art";
import { AgeBadge, GenderMark, MiniStats, SumTag, winMotivationText } from "@/components/RowerCard";
import { StatBadge } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { ALL_STATS, CORE_STATS, statLabel } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { sortRowers } from "@/screens/TeamScreen";
import { t, tm } from "@/i18n";
import { rowerName } from "@/i18n/data";

type Alloc = Record<string, Partial<Record<Stat, number>>>;

/** Unspent Seelenzwilling links in both directions: rower id → partner name. */
function twinPartners(rowers: RowerView[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const r of rowers) {
    const e = r.event;
    if (e?.type !== "seelenzwilling" || e.spent || !e.partnerId) continue;
    out[r.id] = e.partnerName ?? "";
    out[e.partnerId] = r.name;
  }
  return out;
}

function rowerTotal(a: Alloc, id: string): number {
  return Object.values(a[id] ?? {}).reduce<number>((s, n) => s + (n ?? 0), 0);
}

export function TrainingPhase() {
  const { view, you, submit, submitting } = useGame();
  const points = view.phase.points ?? 10;
  const maxRowers = view.phase.maxRowers ?? 0;
  // A camp team needs this many rowers (all of them if the roster is smaller).
  const minRowers = Math.min(view.phase.minRowers ?? 0, you.rowers.length);
  const [alloc, setAlloc] = useState<Alloc>({});
  const [open, setOpen] = useState<Set<string>>(new Set());
  const rowers = useMemo(() => sortRowers(you.rowers), [you.rowers]);
  const twins = useMemo(() => twinPartners(you.rowers), [you.rowers]);
  const { suggest, loading: suggesting } = useSuggestion();

  const draft = (): TrainingAlloc[] => {
    const training: TrainingAlloc[] = [];
    for (const [rowerId, stats] of Object.entries(alloc)) {
      for (const [stat, n] of Object.entries(stats)) if (n && n > 0) training.push({ rowerId, stat, points: n });
    }
    return training;
  };

  useFinishTurn(async () => {
    const d = await suggest({ training: draft() });
    return d && { training: d.training };
  });

  /** Keep the points the player has set and spend the rest. */
  const auto = async () => {
    const d = await suggest({ training: draft() });
    if (!d?.training) return;
    const next: Alloc = {};
    for (const a of d.training)
      next[a.rowerId] = { ...next[a.rowerId], [a.stat]: (next[a.rowerId]?.[a.stat] ?? 0) + a.points };
    setAlloc(next);
    setOpen((s) => new Set([...s, ...Object.keys(next)]));
  };

  const used = Object.keys(alloc).reduce((s, id) => s + rowerTotal(alloc, id), 0);
  const remaining = points - used;
  const trainedRowers = Object.keys(alloc).filter((id) => rowerTotal(alloc, id) > 0);
  const atRowerLimit = maxRowers > 0 && trainedRowers.length >= maxRowers;

  const change = (id: string, stat: Stat, delta: number) => {
    setAlloc((prev) => {
      const cur = prev[id]?.[stat] ?? 0;
      const next = Math.max(0, cur + delta);
      return { ...prev, [id]: { ...prev[id], [stat]: next } };
    });
  };

  // Keep one point for every rower the camp team still needs.
  const reserved = Math.max(0, minRowers - trainedRowers.length);
  const canAddTo = (id: string) =>
    remaining > 0 &&
    (!atRowerLimit || rowerTotal(alloc, id) > 0) &&
    (rowerTotal(alloc, id) > 0 ? remaining > reserved : true);
  const valid =
    remaining === 0 && (maxRowers === 0 || trainedRowers.length <= maxRowers) && trainedRowers.length >= minRowers;

  const send = () => submit({ training: draft() });

  return (
    <PhaseFrame
      title={tm(view.phase.title)}
      prompt={tm(view.phase.prompt)}
      headerExtra={
        <div className="mt-3 flex flex-wrap items-center gap-2">
          {maxRowers > 0 && (
            <span
              className={cn(
                "inline-flex h-8 items-center rounded-full border-2 border-ink px-3 text-sm font-bold",
                atRowerLimit ? "bg-st-training" : "bg-white",
              )}
            >
              {minRowers > 0 && minRowers === maxRowers
                ? t("training.rowerExact", { count: minRowers, picked: trainedRowers.length })
                : t("training.rowerLimit", { max: maxRowers, picked: trainedRowers.length })}
            </span>
          )}
        </div>
      }
      footer={
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1 pl-1" aria-live="polite">
            <p className="flex items-baseline gap-1.5">
              <span className={cn("num text-3xl leading-none", remaining === 0 ? "text-leaf" : "text-ink")}>
                {remaining}
              </span>
              <span className="text-sm font-semibold">{t("training.pointsLeft", { count: points })}</span>
            </p>
            <div className="mt-1 h-2 overflow-hidden rounded-full border border-ink bg-white">
              <div
                className="h-full bg-st-training transition-[width]"
                style={{ width: `${(used / points) * 100}%` }}
              />
            </div>
          </div>
          <Button variant="outline" size="lg" onClick={auto} disabled={suggesting} title={t("training.autoHint")}>
            <Wand2 /> <span className="max-sm:sr-only">{t("common.auto")}</span>
          </Button>
          <Button
            variant="outline"
            size="icon"
            aria-label={t("training.reset")}
            onClick={() => setAlloc({})}
            disabled={used === 0}
          >
            <RotateCcw />
          </Button>
          <Button size="lg" onClick={send} disabled={!valid || submitting}>
            <Send /> {t("training.train")}
          </Button>
        </div>
      }
    >
      <ul className="grid gap-2 lg:grid-cols-2 xl:grid-cols-3">
        {rowers.map((r) => (
          <TrainRow
            key={r.id}
            rower={r}
            alloc={alloc[r.id] ?? {}}
            twin={twins[r.id]}
            open={open.has(r.id)}
            onToggle={() =>
              setOpen((s) => {
                const n = new Set(s);
                if (n.has(r.id)) n.delete(r.id);
                else n.add(r.id);
                return n;
              })
            }
            canAdd={canAddTo(r.id)}
            locked={atRowerLimit && rowerTotal(alloc, r.id) === 0}
            onChange={(stat, d) => change(r.id, stat, d)}
          />
        ))}
      </ul>
    </PhaseFrame>
  );
}

function TrainRow({
  rower,
  alloc,
  twin,
  open,
  onToggle,
  canAdd,
  locked,
  onChange,
}: {
  rower: RowerView;
  alloc: Partial<Record<Stat, number>>;
  twin?: string;
  open: boolean;
  onToggle: () => void;
  canAdd: boolean;
  locked: boolean;
  onChange: (stat: Stat, delta: number) => void;
}) {
  const total = Object.values(alloc).reduce<number>((s, n) => s + (n ?? 0), 0);
  const preview: RowerView = {
    ...rower,
    stats: Object.fromEntries(ALL_STATS.map((s) => [s, (rower.stats[s] ?? 0) + (alloc[s] ?? 0)])),
  };
  return (
    <li
      className={cn(
        "rounded-[14px] border-2 border-ink bg-cream",
        total > 0 && "ring-4 ring-st-training",
        locked && "opacity-60",
      )}
    >
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex min-h-14 w-full items-center gap-2.5 p-1.5 pr-2 text-left lg:pointer-events-none"
      >
        <div className="size-11 shrink-0 overflow-hidden rounded-lg border-2 border-ink">
          <Art artKey={rower.artKey} cardId={rower.id} label={rower.name} thumb />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <span className="truncate num text-lg leading-none text-navy">{rowerName(rower)}</span>
            <AgeBadge age={rower.age} short className="h-5 px-1.5 text-xs" />
            <GenderMark gender={rower.gender} className="size-5 text-[11px]" />
            <SumTag rower={rower} add={total} className="ml-auto" />
          </div>
          {twin && (
            <p className="truncate text-xs font-bold text-muted-foreground">{t("training.twin", { name: twin })}</p>
          )}
          <MiniStats rower={preview} className={cn(open && "max-lg:hidden", "lg:hidden")} />
        </div>
        {total > 0 && (
          <span className="num rounded-full border-2 border-ink bg-st-training px-2 text-lg leading-6">+{total}</span>
        )}
        <ChevronDown className={cn("size-5 shrink-0 transition-transform lg:hidden", open && "rotate-180")} />
      </button>
      <div className={cn("border-t-2 border-ink/10 px-2 pt-1 pb-2", open ? "block" : "hidden", "lg:block")}>
        {CORE_STATS.map((s) => {
          const n = alloc[s] ?? 0;
          return (
            <div key={s} className="flex items-center gap-2 py-0.5">
              <StatBadge stat={s} className="size-7" />
              <span className="min-w-0 flex-1 truncate text-sm font-semibold">{statLabel(s)}</span>
              <span className="w-14 text-right tabular-nums">
                <span className="num text-xl">{(rower.stats[s] ?? 0) + n}</span>
                {n > 0 && <span className="ml-0.5 text-xs font-bold text-leaf">+{n}</span>}
              </span>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  className="grid size-11 place-items-center rounded-xl border-2 border-ink bg-white disabled:opacity-35"
                  onClick={() => onChange(s, -1)}
                  disabled={n === 0}
                  aria-label={t("training.decrease", { stat: statLabel(s), name: rowerName(rower) })}
                >
                  <Minus className="size-4" strokeWidth={3} />
                </button>
                <button
                  type="button"
                  className="grid size-11 place-items-center rounded-xl border-2 border-ink bg-st-training shadow-[0_2px_0_var(--ink)] active:translate-y-[2px] active:shadow-none disabled:opacity-35 disabled:shadow-none"
                  onClick={() => onChange(s, 1)}
                  disabled={!canAdd}
                  aria-label={t("training.increase", { stat: statLabel(s), name: rowerName(rower) })}
                >
                  <Plus className="size-4" strokeWidth={3} />
                </button>
              </div>
            </div>
          );
        })}
        <div className="flex items-center gap-2 py-0.5">
          <StatBadge stat="motivation" className="size-7" />
          <span className="min-w-0 flex-1 text-sm font-semibold">
            {statLabel("motivation")}
            <span className="block text-xs font-normal text-muted-foreground">
              {t("training.notTrainable")}
              {rower.winMotivation ? ` · ${winMotivationText(rower)}` : ""}
            </span>
          </span>
          <span className="w-14 text-right num text-xl tabular-nums">{rower.stats.motivation ?? 0}</span>
          <span className="w-[5.75rem]" aria-hidden />
        </div>
      </div>
    </li>
  );
}
