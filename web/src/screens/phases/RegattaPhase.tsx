import { useMemo, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { AlertTriangle, ArrowLeft, ArrowRight, Check, Eraser, Plus, RotateCcw, Send, Users, Wand2 } from "lucide-react";
import type { BoatView, CompetitionView, Entry, RaceSpec, RowerView, TrainerView } from "@/api/types.gen";
import { useFinishTurn, useGame, useSuggestion } from "@/hooks/game";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Art } from "@/components/Art";
import { AgeBadge, GenderMark, MiniStats, SumTag } from "@/components/RowerCard";
import { TrainerCard } from "@/components/GearCards";
import { WeatherIcon, weatherTint, ShellIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { ageLabel, boatClassLabel, genderPlural, statLabel, weatherLabel } from "@/lib/labels";
import {
  boatPart,
  coxPart,
  coxValue,
  crewProblems,
  crewScore,
  isEligible,
  needsBoat,
  rowerScore,
  trainerAgeBonus,
  trainerBonus,
  trainerPart,
} from "@/lib/score";
import { cn } from "@/lib/utils";
import { fmtNum, t, tm, type UiKey } from "@/i18n";
import { boatName, stationName, raceName as raceLabel, rowerName, trainerName } from "@/i18n/data";

type Step = "weather" | "trainer" | "lineup";

interface Draft {
  seats: (string | undefined)[];
  boatId?: string;
  /** The cox (races with race.cox): any own rower outside this crew, also one rowing elsewhere. */
  coxId?: string;
}

export function RegattaPhase() {
  const { view } = useGame();
  const comp = view.phase.competition;
  // The contract marks competition optional; without it there is nothing to line up for.
  if (!comp) return null;
  return <RegattaPlanner comp={comp} />;
}

function RegattaPlanner({ comp }: { comp: CompetitionView }) {
  const { view, you, submit, submitting } = useGame();
  const hasWeather = !!comp.weather;
  const [step, setStep] = useState<Step>(hasWeather ? "weather" : "trainer");
  const [trainerId, setTrainerId] = useState<string | undefined>(() => {
    // Age bonuses are estimated per seat by the share of own rowers they cover.
    const perSeat = (tr: TrainerView) =>
      trainerBonus(tr, comp) + trainerAgeBonus(tr, comp, you.rowers) / Math.max(1, you.rowers.length);
    const best = [...you.trainers].sort((a, b) => perSeat(b) - perSeat(a))[0];
    return best?.id;
  });
  const [lineup, setLineup] = useState<Record<string, Draft>>({});
  const trainer = you.trainers.find((tr) => tr.id === trainerId);
  const { suggest, loading: suggesting } = useSuggestion();

  /** The trainer and lineup so far, completed: started races first, then the biggest boats. */
  const complete = () =>
    suggest({
      trainerId,
      entries: Object.entries(lineup).map(([raceId, d]) => ({
        raceId,
        rowerIds: Array.from(d.seats, (id) => id ?? ""),
        boatId: d.boatId,
        coxId: d.coxId,
      })),
    });

  useFinishTurn(async () => {
    const d = await complete();
    return d && { trainerId: d.trainerId, entries: d.entries };
  });

  const auto = async () => {
    const d = await complete();
    if (!d) return;
    const next: Record<string, Draft> = {};
    for (const e of d.entries ?? []) next[e.raceId] = { seats: [...e.rowerIds], boatId: e.boatId, coxId: e.coxId };
    setLineup(next);
    setTrainerId(d.trainerId || undefined);
  };

  const steps: { id: Step; label: string }[] = [
    ...(hasWeather ? [{ id: "weather" as const, label: t("regatta.step.weather") }] : []),
    { id: "trainer", label: t("regatta.step.trainer") },
    { id: "lineup", label: t("regatta.step.lineup") },
  ];

  const stepper = (
    <ol className="mt-3 flex gap-1.5" aria-label={t("regatta.steps")}>
      {steps.map((s, i) => {
        const idx = steps.findIndex((x) => x.id === step);
        const state = i < idx ? "done" : i === idx ? "now" : "next";
        return (
          <li key={s.id} className="min-w-0 flex-1">
            <button
              type="button"
              onClick={() => i <= idx && setStep(s.id)}
              disabled={i > idx}
              aria-current={state === "now" ? "step" : undefined}
              className={cn(
                "flex min-h-11 w-full items-center gap-1.5 rounded-xl border-2 border-ink px-2 text-left text-sm font-bold max-[380px]:gap-1 max-[380px]:px-1.5 max-[380px]:text-xs",
                state === "now" ? "bg-navy text-white" : state === "done" ? "bg-st-regatta" : "bg-white/60 text-ink/60",
              )}
            >
              <span className="num text-lg leading-none">{i + 1}</span>
              <span className="truncate">{s.label}</span>
            </button>
          </li>
        );
      })}
    </ol>
  );

  if (step === "weather") {
    return (
      <PhaseFrame
        title={stationName(view.calendar[view.current])}
        prompt={t("regatta.weatherPrompt")}
        headerExtra={stepper}
        footer={
          <Button size="lg" className="w-full" onClick={() => setStep("trainer")}>
            {t("regatta.chooseTrainer")} <ArrowRight />
          </Button>
        }
      >
        <WeatherReveal comp={comp} />
      </PhaseFrame>
    );
  }

  if (step === "trainer") {
    return (
      <PhaseFrame
        title={stationName(view.calendar[view.current])}
        prompt={
          hasWeather
            ? t("regatta.trainerPromptWeather", { weather: weatherLabel(comp.weather) })
            : t("regatta.trainerPrompt")
        }
        headerExtra={
          <>
            {stepper}
            {!hasWeather && <CompetitionFacts comp={comp} />}
          </>
        }
        footer={
          <div className="flex gap-2">
            {hasWeather && (
              <Button variant="outline" size="icon" aria-label={t("common.back")} onClick={() => setStep("weather")}>
                <ArrowLeft />
              </Button>
            )}
            <Button size="lg" className="flex-1" onClick={() => setStep("lineup")}>
              {t("regatta.step.lineup")} <ArrowRight />
            </Button>
          </div>
        }
      >
        <ul
          className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3"
          role="radiogroup"
          aria-label={t("regatta.step.trainer")}
        >
          {you.trainers.map((tr) => {
            const on = tr.id === trainerId;
            return (
              <li key={tr.id}>
                <button
                  type="button"
                  role="radio"
                  aria-checked={on}
                  onClick={() => setTrainerId(on ? undefined : tr.id)}
                  className="relative w-full text-left"
                >
                  <TrainerCard
                    trainer={tr}
                    weather={comp.weather ?? "normal"}
                    todayBonus={trainerBonus(tr, comp)}
                    className={cn(on && "outline-4 outline-offset-4 outline-lake")}
                  />
                  {on && (
                    <span className="absolute -top-3 -left-3 grid size-8 place-items-center rounded-full border-2 border-ink bg-lake text-white">
                      <Check className="size-5" strokeWidth={3} />
                    </span>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
        <p className="mt-3 text-sm text-muted-foreground">
          {t("regatta.trainerPerSeat", { factor: fmtNum(trainerFactor(comp)) })}
        </p>
      </PhaseFrame>
    );
  }

  return (
    <LineupBuilder
      comp={comp}
      trainer={trainer}
      lineup={lineup}
      setLineup={setLineup}
      stepper={stepper}
      onBack={() => setStep("trainer")}
      onAuto={() => void auto()}
      suggesting={suggesting}
      submitting={submitting}
      onSubmit={(entries) => submit({ trainerId, entries })}
    />
  );
}

/** rules.json trainerFactor as seen in the race hints (trainerScale per seat). */
function trainerFactor(comp: CompetitionView): number {
  const r = comp.races.find((x) => x.seats > 0);
  return r ? r.trainerScale / r.seats : 1;
}

function weightsText(comp: CompetitionView): string {
  return Object.entries(comp.weights)
    .filter(([, w]) => w > 0)
    .sort((a, b) => b[1] - a[1])
    .map(([s, w]) => `${statLabel(s)} ×${fmtNum(w)}`)
    .join(", ");
}

/** How each stat is aggregated over a crew (comp.crewAggregation), in display order. */
function aggregationText(comp: CompetitionView): string {
  return Object.entries(comp.crewAggregation ?? {})
    .map(([s, mode]) => `${statLabel(s)} ${t(`agg.${mode}` as UiKey)}`)
    .join(", ");
}

function CompetitionFacts({ comp }: { comp: CompetitionView }) {
  const aggs = aggregationText(comp);
  return (
    <div className="mt-3 rounded-xl border-2 border-ink bg-white/70 p-2.5 text-sm">
      <p>
        <span className="font-bold">{t("regatta.weighted")}</span> {weightsText(comp)}
      </p>
      {comp.races.some((r) => r.seats > 1) && aggs && (
        <p className="mt-0.5 text-muted-foreground">{t("regatta.crewRule", { aggs })}</p>
      )}
      {comp.notes?.map((n, i) => (
        <p key={i} className="mt-0.5 text-muted-foreground">
          {tm(n)}
        </p>
      ))}
    </div>
  );
}

function WeatherReveal({ comp }: { comp: CompetitionView }) {
  const w = comp.weather ?? "normal";
  return (
    <div className="grid gap-3 md:grid-cols-[minmax(0,20rem)_1fr] md:items-start">
      <div
        className={cn(
          "mx-auto flex aspect-[5/4] w-full max-w-[17rem] flex-col items-center justify-center rounded-[22px] border-2 border-ink shadow-[0_3px_0_var(--ink)] motion-safe:animate-flip-in",
          weatherTint(w),
        )}
      >
        <WeatherIcon weather={w} className="size-20" strokeWidth={1.6} />
        <p className="mt-2 num text-4xl leading-none">{weatherLabel(w)}</p>
      </div>
      <CompetitionFacts comp={comp} />
    </div>
  );
}

// ---------------- lineup ----------------

function raceRule(race: RaceSpec): string {
  const ages =
    race.ages?.length === 3 || !race.ages?.length ? t("regatta.allAges") : race.ages.map((a) => ageLabel(a)).join(", ");
  const genders = race.genders?.length === 1 ? genderPlural(race.genders[0]) : t("regatta.allGenders");
  return t("regatta.raceRule", { genders, ages });
}

function LineupBuilder({
  comp,
  trainer,
  lineup,
  setLineup,
  stepper,
  onBack,
  onAuto,
  suggesting,
  onSubmit,
  submitting,
}: {
  comp: CompetitionView;
  trainer?: TrainerView;
  lineup: Record<string, Draft>;
  setLineup: Dispatch<SetStateAction<Record<string, Draft>>>;
  stepper: ReactNode;
  onBack: () => void;
  onAuto: () => void;
  suggesting: boolean;
  onSubmit: (entries: Entry[]) => void;
  submitting: boolean;
}) {
  const { you, view } = useGame();
  const [slot, setSlot] = useState<{ raceId: string; seat: number } | null>(null);
  const [coxSlot, setCoxSlot] = useState<string | null>(null);
  // Points per seat today: card effect + mood, × rules.json trainerFactor.
  const tBonus = trainerBonus(trainer, comp) * trainerFactor(comp);
  const rowerById = useMemo(() => new Map(you.rowers.map((r) => [r.id, r])), [you.rowers]);

  /** rowerId -> race name it is already entered in */
  const usedIn = useMemo(() => {
    const m = new Map<string, string>();
    for (const race of comp.races) for (const id of lineup[race.id]?.seats ?? []) if (id) m.set(id, race.id);
    return m;
  }, [lineup, comp.races]);

  const draftFor = (race: RaceSpec): Draft => lineup[race.id] ?? { seats: Array(race.seats).fill(undefined) };

  const setDraft = (raceId: string, d: Draft) => setLineup((l) => ({ ...l, [raceId]: d }));

  /** boatId -> raceId of the first race (with rowers) that uses it: a boat starts once per competition. */
  const boatUsedIn = useMemo(() => {
    const m = new Map<string, string>();
    for (const race of comp.races) {
      const d = lineup[race.id];
      if (d?.boatId && needsBoat(race) && d.seats.some(Boolean) && !m.has(d.boatId)) m.set(d.boatId, race.id);
    }
    return m;
  }, [lineup, comp.races]);
  const raceName = (id: string) => {
    const r = comp.races.find((x) => x.id === id);
    return r ? raceLabel(r) : "";
  };

  const status = comp.races.map((race) => {
    const d = draftFor(race);
    const crew = d.seats.map((id) => (id ? rowerById.get(id) : undefined));
    const filled = crew.filter(Boolean).length;
    const boat = needsBoat(race) ? you.boats.find((b) => b.id === d.boatId) : undefined;
    const cox = race.cox && d.coxId ? rowerById.get(d.coxId) : undefined;
    const problems = crewProblems(race, crew, !!boat, !!cox);
    const owner = boat ? boatUsedIn.get(boat.id) : undefined;
    if (filled > 0 && owner && owner !== race.id)
      problems.push(t("regatta.boatAlreadyStarts", { boat: boat ? boatName(boat) : "", race: raceName(owner) }));
    return { race, d, crew, cox, filled, boat, problems, complete: filled === race.seats && problems.length === 0 };
  });
  const complete = status.filter((s) => s.complete);
  const blocking = status.filter((s) => s.filled > 0 && !s.complete);

  const send = () => {
    onSubmit(
      complete.map((s) => ({
        raceId: s.race.id,
        rowerIds: s.d.seats as string[],
        boatId: needsBoat(s.race) ? s.d.boatId : undefined,
        coxId: s.cox?.id,
      })),
    );
  };

  const activeRace = slot ? comp.races.find((r) => r.id === slot.raceId) : undefined;
  const coxRace = coxSlot ? comp.races.find((r) => r.id === coxSlot) : undefined;

  return (
    <PhaseFrame
      title={stationName(view.calendar[view.current])}
      prompt={t("regatta.lineupPrompt")}
      headerExtra={
        <>
          {stepper}
          <div className="mt-3 flex flex-wrap gap-1.5 text-sm">
            {comp.weather && (
              <span
                className={cn(
                  "inline-flex h-8 items-center gap-1 rounded-full border-2 border-ink px-2.5 font-bold",
                  weatherTint(comp.weather),
                )}
              >
                <WeatherIcon weather={comp.weather} className="size-4" /> {weatherLabel(comp.weather)}
              </span>
            )}
            <span className="inline-flex h-8 items-center gap-1 rounded-full border-2 border-ink bg-white px-2.5 font-bold">
              {trainer
                ? `${trainerName(trainer)}: ${tBonus === 0 ? t("regatta.noBonus") : t("regatta.perSeat", { bonus: tBonus > 0 ? `+${fmtNum(tBonus)}` : fmtNum(tBonus) })}`
                : t("regatta.noTrainer")}
            </span>
            <span className="inline-flex h-8 items-center rounded-full border-2 border-ink bg-white px-2.5 font-semibold">
              {weightsText(comp)}
            </span>
            {status.some((s) => s.filled > 0) && (
              <Button variant="outline" size="sm" className="min-h-11" onClick={() => setLineup({})}>
                <RotateCcw /> {t("regatta.reset")}
              </Button>
            )}
          </div>
        </>
      }
      footer={
        <div className="flex items-center gap-2">
          <Button variant="outline" size="icon" aria-label={t("regatta.backToTrainer")} onClick={onBack}>
            <ArrowLeft />
          </Button>
          <Button
            variant="outline"
            size="lg"
            onClick={onAuto}
            disabled={suggesting}
            title={t("regatta.autoHint")}
            aria-label={t("regatta.autoHint")}
          >
            <Wand2 /> <span className="max-sm:sr-only">{t("common.auto")}</span>
          </Button>
          <div className="min-w-0 flex-1 text-sm leading-tight">
            <p className="font-bold">{t("regatta.entered", { n: complete.length, count: comp.races.length })}</p>
            {blocking.length > 0 ? (
              <p className="flex items-center gap-1 truncate text-destructive">
                <AlertTriangle className="size-3.5 shrink-0" /> {raceLabel(blocking[0].race)}: {blocking[0].problems[0]}
              </p>
            ) : (
              complete.length === 0 && <p className="text-muted-foreground">{t("regatta.noneEntered")}</p>
            )}
          </div>
          <Button size="lg" onClick={send} disabled={blocking.length > 0 || submitting}>
            <Send /> {t("regatta.submit")}
          </Button>
        </div>
      }
    >
      <ul className="grid gap-3 lg:grid-cols-2">
        {status.map(({ race, d, crew, cox, boat, problems, complete: ok, filled }) => {
          const rowers = crew.filter((r): r is RowerView => !!r);
          const est =
            crewScore(rowers, comp) +
            coxPart(race, cox, comp) +
            boatPart(race, boat, comp) +
            (filled ? trainerPart(race, trainer, comp, rowers) : 0);
          const boats = you.boats.filter((b) => b.class === race.class).sort((a, b) => b.value - a.value);
          return (
            <li key={race.id} className={cn("rounded-[16px] bg-cream p-3 cut", ok && "bg-[#eef7e6]")}>
              <header className="flex items-start gap-2">
                <div className="min-w-0 flex-1">
                  <h3 className="num text-xl leading-tight">{raceLabel(race)}</h3>
                  <p className="mt-0.5 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                    <span className="inline-flex items-center gap-1 rounded-md bg-navy px-1.5 py-0.5 font-bold text-white">
                      <ShellIcon className="h-3 w-5" /> {boatClassLabel(race.class)}
                    </span>
                    {race.mixed && (
                      <span className="rounded-md bg-st-event px-1.5 py-0.5 font-bold text-ink">
                        {t("regatta.mixed")}
                      </span>
                    )}
                    <span>{raceRule(race)}</span>
                  </p>
                </div>
                <div className="text-right">
                  <p className="text-[11px] font-semibold text-muted-foreground">{t("regatta.estimated")}</p>
                  <p className="num text-3xl leading-none">{filled ? est : "–"}</p>
                  {race.guests?.map((g) => (
                    <p
                      key={g.name}
                      className="mt-0.5 text-[11px] font-semibold whitespace-nowrap text-muted-foreground"
                      title={t("regatta.guestCrew")}
                    >
                      {t("regatta.guestScore", { name: g.name, score: g.score })}
                    </p>
                  ))}
                </div>
              </header>

              <div
                className={cn(
                  "mt-2 grid gap-1.5",
                  race.seats >= 4
                    ? "grid-cols-2 sm:grid-cols-4 lg:grid-cols-2 xl:grid-cols-4"
                    : race.seats === 2
                      ? "grid-cols-2"
                      : "grid-cols-1",
                )}
              >
                {d.seats.map((id, seat) => {
                  const r = id ? rowerById.get(id) : undefined;
                  return (
                    <button
                      key={seat}
                      type="button"
                      onClick={() => setSlot({ raceId: race.id, seat })}
                      className={cn(
                        "flex min-h-12 items-center gap-2 rounded-xl border-2 px-1.5 text-left",
                        r ? "border-ink bg-white" : "border-dashed border-ink/50 bg-white/40 text-ink/60",
                      )}
                      aria-label={
                        r
                          ? t("regatta.seatChange", { n: seat + 1, name: rowerName(r) })
                          : t("regatta.seatFill", { n: seat + 1 })
                      }
                    >
                      {r ? (
                        <>
                          <span className="size-8 shrink-0 overflow-hidden rounded-md border-2 border-ink">
                            <Art artKey={r.artKey} cardId={r.id} label={r.name} thumb />
                          </span>
                          <span className="min-w-0 flex-1 truncate font-display text-base font-bold">
                            {rowerName(r)}
                          </span>
                          <span className="text-xs font-bold tabular-nums text-muted-foreground">
                            {Math.round(rowerScore(r, comp.weights))}
                          </span>
                        </>
                      ) : (
                        <>
                          <Plus className="size-4 shrink-0" />
                          <span className="text-sm font-semibold">{t("regatta.seat", { n: seat + 1 })}</span>
                        </>
                      )}
                    </button>
                  );
                })}
              </div>

              {race.cox && (
                <div className="mt-1.5">
                  <button
                    type="button"
                    onClick={() => setCoxSlot(race.id)}
                    className={cn(
                      "flex min-h-12 w-full items-center gap-2 rounded-xl border-2 px-1.5 text-left",
                      cox ? "border-ink bg-white" : "border-dashed border-ink/50 bg-white/40 text-ink/60",
                    )}
                    aria-label={cox ? t("regatta.coxChange", { name: rowerName(cox) }) : t("regatta.coxFill")}
                    title={t("regatta.coxHint")}
                  >
                    {cox ? (
                      <>
                        <span className="size-8 shrink-0 overflow-hidden rounded-md border-2 border-ink">
                          <Art artKey={cox.artKey} cardId={cox.id} label={cox.name} thumb />
                        </span>
                        <span className="min-w-0 flex-1 truncate font-display text-base font-bold">
                          {rowerName(cox)}
                        </span>
                        <span className="rounded-md bg-navy px-1.5 py-0.5 text-[11px] font-bold text-white">
                          {t("regatta.cox")}
                        </span>
                        <span className="text-xs font-bold tabular-nums text-muted-foreground">
                          {coxPart(race, cox, comp)}
                        </span>
                      </>
                    ) : (
                      <>
                        <Plus className="size-4 shrink-0" />
                        <span className="text-sm font-semibold">
                          {race.cox === "required" ? t("regatta.cox") : t("regatta.coxOptional")}
                        </span>
                      </>
                    )}
                  </button>
                </div>
              )}

              {needsBoat(race) && (
                <BoatPicker
                  scale={race.boatScale}
                  loan={!!race.loanBoat}
                  loanValue={race.fixedBoatValue ?? 0}
                  boats={boats}
                  value={filled > 0 || !d.boatId || !boatUsedIn.has(d.boatId) ? d.boatId : undefined}
                  usedIn={(id) => {
                    const owner = boatUsedIn.get(id);
                    return owner && owner !== race.id ? raceName(owner) : undefined;
                  }}
                  onChange={(boatId) => setDraft(race.id, { ...d, boatId })}
                />
              )}
              {race.class === "8x" && (
                <div className="mt-2 flex items-center gap-3">
                  <div className="aspect-[3/2] w-24 shrink-0 overflow-hidden rounded-[8px] border-2 border-ink">
                    <Art artKey="boat-8x" label={boatClassLabel("8x")} />
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {t("regatta.ownEight", { value: race.fixedBoatValue ?? 0 })}
                  </p>
                </div>
              )}

              {(problems.length > 0 || filled > 0) && (
                <div className="mt-2 flex items-center gap-2">
                  {problems.length > 0 && (
                    <ul className="min-w-0 flex-1 text-xs font-semibold text-destructive">
                      {problems.map((p) => (
                        <li key={p} className="flex items-center gap-1">
                          <AlertTriangle className="size-3.5 shrink-0" /> {p}
                        </li>
                      ))}
                    </ul>
                  )}
                  {ok && <p className="flex-1 text-xs font-bold text-leaf">{t("regatta.ready")}</p>}
                  <Button
                    variant="ghost"
                    size="sm"
                    className="ml-auto min-h-11"
                    onClick={() => setDraft(race.id, { seats: Array(race.seats).fill(undefined) })}
                  >
                    <Eraser /> {t("regatta.clear")}
                  </Button>
                </div>
              )}
            </li>
          );
        })}
      </ul>

      <Sheet open={!!slot} onOpenChange={(o) => !o && setSlot(null)}>
        <SheetContent
          side="bottom"
          className="max-h-[85dvh] gap-2 rounded-t-[22px] border-t-2 border-ink bg-cream pb-[calc(var(--safe-bottom)+0.75rem)] md:mx-auto md:max-w-2xl"
        >
          {activeRace && slot && (
            <RowerPicker
              race={activeRace}
              comp={comp}
              seat={slot.seat}
              draft={draftFor(activeRace)}
              usedIn={usedIn}
              raceName={(id) => {
                const r = comp.races.find((x) => x.id === id);
                return r ? raceLabel(r) : "";
              }}
              onPick={(rowerId) => {
                const d = draftFor(activeRace);
                const seats = [...d.seats];
                const existing = seats.indexOf(rowerId);
                if (existing >= 0) seats[existing] = seats[slot.seat];
                seats[slot.seat] = rowerId;
                // A rower cannot row and cox in the same boat.
                const coxId = d.coxId === rowerId ? undefined : d.coxId;
                // Preselect the best own boat of the class on first placement.
                const best = you.boats
                  .filter(
                    (b) =>
                      b.class === activeRace.class && (!boatUsedIn.has(b.id) || boatUsedIn.get(b.id) === activeRace.id),
                  )
                  .sort((a, b) => b.value - a.value)[0];
                const beatsLoan = !activeRace.loanBoat || (best?.value ?? 0) > (activeRace.fixedBoatValue ?? 0);
                const first = !d.seats.some(Boolean);
                const boatId = d.boatId ?? (first && needsBoat(activeRace) && beatsLoan ? best?.id : undefined);
                setDraft(activeRace.id, { ...d, seats, boatId, coxId });
                // Advance to the next empty seat in this race, or close.
                const nextEmpty = seats.findIndex((s) => !s);
                setSlot(nextEmpty >= 0 ? { raceId: activeRace.id, seat: nextEmpty } : null);
              }}
              onClear={() => {
                const d = draftFor(activeRace);
                const seats = [...d.seats];
                seats[slot.seat] = undefined;
                setDraft(activeRace.id, { ...d, seats });
                setSlot(null);
              }}
            />
          )}
        </SheetContent>
      </Sheet>

      <Sheet open={!!coxSlot} onOpenChange={(o) => !o && setCoxSlot(null)}>
        <SheetContent
          side="bottom"
          className="max-h-[85dvh] gap-2 rounded-t-[22px] border-t-2 border-ink bg-cream pb-[calc(var(--safe-bottom)+0.75rem)] md:mx-auto md:max-w-2xl"
        >
          {coxRace && (
            <CoxPicker
              race={coxRace}
              comp={comp}
              draft={draftFor(coxRace)}
              onPick={(coxId) => {
                setDraft(coxRace.id, { ...draftFor(coxRace), coxId });
                setCoxSlot(null);
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </PhaseFrame>
  );
}

function BoatPicker({
  boats,
  value,
  usedIn,
  loan,
  loanValue,
  scale,
  onChange,
}: {
  boats: BoatView[];
  value?: string;
  usedIn: (boatId: string) => string | undefined;
  loan: boolean;
  loanValue: number;
  scale: number;
  onChange: (id: string | undefined) => void;
}) {
  if (boats.length === 0 && !loan) {
    return <p className="mt-2 text-xs font-semibold text-destructive">{t("regatta.noBoatOfClass")}</p>;
  }
  return (
    <div className="mt-2">
      <p className="mb-1 text-xs font-semibold text-muted-foreground">
        {scale !== 1 ? t("regatta.boatScaled", { scale: fmtNum(scale) }) : t("regatta.boat")}
      </p>
      <div className="flex flex-wrap gap-1.5" role="radiogroup" aria-label={t("regatta.boat")}>
        {loan && (
          <button
            type="button"
            role="radio"
            aria-checked={!value}
            onClick={() => onChange(undefined)}
            className={cn(
              "inline-flex min-h-11 items-center gap-1.5 rounded-xl border-2 border-ink px-2.5 text-sm font-bold",
              !value ? "bg-navy text-white" : "bg-white",
            )}
          >
            {t("regatta.loanBoat")}
            <span
              className={cn("num rounded-md px-1 text-base leading-tight", !value ? "bg-white/20" : "bg-st-regatta")}
            >
              {loanValue}
            </span>
          </button>
        )}
        {boats.map((b) => {
          const on = b.id === value;
          const elsewhere = usedIn(b.id);
          return (
            <button
              key={b.id}
              type="button"
              role="radio"
              aria-checked={on}
              disabled={!!elsewhere && !on}
              title={elsewhere ? t("regatta.alreadyStarts", { race: elsewhere }) : undefined}
              onClick={() => onChange(on && !loan ? undefined : b.id)}
              className={cn(
                "inline-flex min-h-11 items-center gap-1.5 rounded-xl border-2 border-ink px-2.5 text-left text-sm font-bold",
                on ? (elsewhere ? "bg-destructive text-white" : "bg-navy text-white") : "bg-white",
                elsewhere && !on && "border-dashed opacity-60",
              )}
            >
              <span className="flex flex-col leading-tight">
                {boatName(b)}
                {elsewhere && (
                  <span className="text-[11px] font-semibold">{t("regatta.starts", { race: elsewhere })}</span>
                )}
              </span>
              <span className={cn("num rounded-md px-1 text-base leading-tight", on ? "bg-white/20" : "bg-st-regatta")}>
                {b.value}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}

/** Picks the cox of a race: every own rower except this boat's crew, sorted by cox value. */
function CoxPicker({
  race,
  comp,
  draft,
  onPick,
}: {
  race: RaceSpec;
  comp: CompetitionView;
  draft: Draft;
  onPick: (id: string | undefined) => void;
}) {
  const { you } = useGame();
  const rowers = you.rowers
    .map((r) => ({ r, value: coxPart(race, r, comp), inBoat: draft.seats.includes(r.id) }))
    .sort((a, b) => Number(a.inBoat) - Number(b.inBoat) || b.value - a.value);
  return (
    <>
      <SheetHeader className="pr-14 pb-0">
        <SheetTitle className="font-display text-2xl leading-tight">
          {t("regatta.coxPickerTitle", { race: raceLabel(race) })}
        </SheetTitle>
        <SheetDescription>{t("regatta.coxPickerSorted")}</SheetDescription>
      </SheetHeader>
      <div className="overflow-y-auto px-4">
        {draft.coxId && (
          <Button variant="outline" className="mb-2 w-full" onClick={() => onPick(undefined)}>
            <Eraser /> {race.cox === "optional" ? t("regatta.noCox") : t("regatta.clearSeat")}
          </Button>
        )}
        <ul className="flex flex-col gap-1.5 pb-2">
          {rowers.map(({ r, value, inBoat }) => {
            const isCurrent = r.id === draft.coxId;
            return (
              <li key={r.id}>
                <button
                  type="button"
                  disabled={inBoat || isCurrent}
                  onClick={() => onPick(r.id)}
                  className={cn(
                    "flex min-h-14 w-full items-center gap-2.5 rounded-xl border-2 border-ink bg-white p-1.5 pr-2.5 text-left disabled:cursor-not-allowed",
                    inBoat && "opacity-45",
                    isCurrent && "bg-st-regatta",
                  )}
                >
                  <span className="size-11 shrink-0 overflow-hidden rounded-lg border-2 border-ink">
                    <Art artKey={r.artKey} cardId={r.id} label={r.name} thumb />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1.5">
                      <span className="truncate num text-lg leading-none text-navy">{rowerName(r)}</span>
                      <AgeBadge age={r.age} short className="h-5 px-1.5 text-xs" />
                      <GenderMark gender={r.gender} className="size-5 text-[11px]" />
                    </span>
                    {inBoat ? (
                      <span className="mt-1 block text-xs font-semibold">{t("regatta.inThisBoat")}</span>
                    ) : (
                      <MiniStats rower={r} highlight={["technik", "motivation"]} />
                    )}
                  </span>
                  <span className="text-right">
                    <span className="block num text-2xl leading-none">
                      {race.coxScale ? value : Math.round(coxValue(r, comp.weights))}
                    </span>
                    <span className="text-[10px] font-semibold text-muted-foreground">{t("regatta.coxValue")}</span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </div>
    </>
  );
}

function RowerPicker({
  race,
  comp,
  seat,
  draft,
  usedIn,
  raceName,
  onPick,
  onClear,
}: {
  race: RaceSpec;
  comp: CompetitionView;
  seat: number;
  draft: Draft;
  usedIn: Map<string, string>;
  raceName: (id: string) => string;
  onPick: (id: string) => void;
  onClear: () => void;
}) {
  const { you } = useGame();
  const current = draft.seats[seat];
  const eligible = you.rowers
    .filter((r) => isEligible(r, race))
    .map((r) => ({ r, score: rowerScore(r, comp.weights) }))
    .sort((a, b) => b.score - a.score);
  const ineligible = you.rowers.length - eligible.length;
  // Every stat counts (baseStatWeight); highlight the ones the competition weights above that.
  const minWeight = Math.min(...Object.values(comp.weights));
  const highlight = Object.entries(comp.weights)
    .filter(([, w]) => w > minWeight)
    .map(([s]) => s);
  return (
    <>
      <SheetHeader className="pr-14 pb-0">
        <SheetTitle className="font-display text-2xl leading-tight">
          {t("regatta.pickerTitle", { race: raceLabel(race), n: seat + 1 })}
        </SheetTitle>
        <SheetDescription>
          {t("regatta.pickerSorted")} {ineligible > 0 && t("regatta.ineligible", { count: ineligible })}
        </SheetDescription>
      </SheetHeader>
      <div className="overflow-y-auto px-4">
        {current && (
          <Button variant="outline" className="mb-2 w-full" onClick={onClear}>
            <Eraser /> {t("regatta.clearSeat")}
          </Button>
        )}
        {eligible.length === 0 && (
          <p className="flex items-center gap-2 rounded-xl border-2 border-ink bg-white p-3 text-sm">
            <Users className="size-4" /> {t("regatta.noEligible")}
          </p>
        )}
        <ul className="flex flex-col gap-1.5 pb-2">
          {eligible.map(({ r, score }) => {
            const other = usedIn.get(r.id);
            const inThisRace = other === race.id;
            const blocked = !!other && !inThisRace;
            const isCurrent = r.id === current;
            return (
              <li key={r.id}>
                <button
                  type="button"
                  disabled={blocked || isCurrent}
                  onClick={() => onPick(r.id)}
                  className={cn(
                    "flex min-h-14 w-full items-center gap-2.5 rounded-xl border-2 border-ink bg-white p-1.5 pr-2.5 text-left disabled:cursor-not-allowed",
                    blocked && "opacity-45",
                    isCurrent && "bg-st-regatta",
                  )}
                >
                  <span className="size-11 shrink-0 overflow-hidden rounded-lg border-2 border-ink">
                    <Art artKey={r.artKey} cardId={r.id} label={r.name} thumb />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1.5">
                      <span className="truncate num text-lg leading-none text-navy">{rowerName(r)}</span>
                      <AgeBadge age={r.age} short className="h-5 px-1.5 text-xs" />
                      <GenderMark gender={r.gender} className="size-5 text-[11px]" />
                      <SumTag rower={r} className="ml-auto" />
                    </span>
                    {blocked ? (
                      <span className="mt-1 block truncate text-xs font-semibold">
                        {t("regatta.alreadyStarts", { race: raceName(other) })}
                      </span>
                    ) : inThisRace && !isCurrent ? (
                      <span className="mt-1 block text-xs font-semibold">{t("regatta.swapInBoat")}</span>
                    ) : (
                      <MiniStats rower={r} highlight={highlight} />
                    )}
                  </span>
                  <span className="text-right">
                    <span className="block num text-2xl leading-none">{Math.round(score)}</span>
                    <span className="text-[10px] font-semibold text-muted-foreground">{t("regatta.raceValue")}</span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </div>
    </>
  );
}
