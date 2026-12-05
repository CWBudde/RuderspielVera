import { t } from "@/i18n";
import type {
  Aggregation,
  CompetitionView,
  BoatView,
  RaceSpec,
  RowerView,
  Stat,
  TrainerEffect,
  TrainerView,
} from "@/api/types.gen";

/**
 * Client-side estimates of the engine's race scoring (docs/poc-rules.md "Scoring"):
 * crew = round(seats × Σ weight_s · A_s), where A_s aggregates stat s over the crew as
 * comp.crewAggregation says (mean, median, …); race = crew + cox + boat + trainer (+ events − penalties).
 * The engine is authoritative; these numbers only guide lineup choices.
 */

/** A rower's strength alone: Σ weight_s · stat_s (what the rower scores as a single sculler). */
export function rowerScore(rower: RowerView, weights: CompetitionView["weights"]): number {
  let sum = 0;
  for (const [stat, w] of Object.entries(weights)) {
    sum += w * (rower.stats[stat as Stat] ?? 0);
  }
  return sum;
}

/** Mirrors engine.Aggregate: one stat of a crew combined by mode (median of an even count = mean of the middle two). */
export function aggregate(mode: Aggregation | undefined, values: number[]): number {
  if (values.length === 0) return 0;
  const v = [...values].sort((a, b) => a - b);
  const n = v.length;
  const mean = v.reduce((a, x) => a + x, 0) / n;
  const median = n % 2 === 0 ? (v[n / 2 - 1] + v[n / 2]) / 2 : v[(n - 1) / 2];
  switch (mode) {
    case "median":
      return median;
    case "meanMedian":
      return (mean + median) / 2;
    case "medianMax":
      return (median + v[n - 1]) / 2;
    default:
      return mean;
  }
}

/** Crew part of an entry (engine CrewValue, rounded): seats × Σ weight × aggregate. */
export function crewScore(rowers: RowerView[], comp: Pick<CompetitionView, "weights" | "crewAggregation">): number {
  if (rowers.length === 0) return 0;
  let total = 0;
  for (const [stat, w] of Object.entries(comp.weights)) {
    if (!w) continue;
    const values = rowers.map((r) => r.stats[stat as Stat] ?? 0);
    total += w * aggregate(comp.crewAggregation?.[stat as Stat], values);
  }
  return Math.round(rowers.length * total);
}

/** A cox's strength: only Technik and Motivation count, weighted like the competition (engine CoxValue). */
export function coxValue(rower: RowerView, weights: CompetitionView["weights"]): number {
  return (
    (weights.technik ?? 0) * (rower.stats.technik ?? 0) + (weights.motivation ?? 0) * (rower.stats.motivation ?? 0)
  );
}

/** Cox part of an entry: coxValue × race.coxScale (rules.json coxFactor), rounded; 0 without a cox. */
export function coxPart(race: RaceSpec, cox: RowerView | undefined, comp: Pick<CompetitionView, "weights">): number {
  if (!cox || !race.cox) return 0;
  return Math.round(coxValue(cox, comp.weights) * (race.coxScale ?? 0));
}

function effectApplies(e: TrainerEffect, comp: CompetitionView): boolean {
  const weatherOk = !e.weather || e.weather === comp.weather;
  const contextOk = !e.context || e.context === (comp.context ?? "");
  return weatherOk && contextOk;
}

/**
 * Trainer effect per seat under the competition's weather and context (TrainerEffect.context),
 * plus the trainer's current mood (Laune), which the engine adds per seat as well. Age bonuses
 * (TrainerEffect.ages) are not included: they depend on the crew, see trainerAgeBonus.
 */
export function trainerBonus(trainer: TrainerView | undefined, comp: CompetitionView): number {
  if (!trainer) return 0;
  let total = trainer.mood ?? 0;
  for (const e of trainer.effects ?? []) {
    if (!e.ages?.length && effectApplies(e, comp)) total += e.value;
  }
  return total;
}

/** Number of crew rowers each matching age bonus counts for, times its value (unscaled). */
export function trainerAgeBonus(trainer: TrainerView | undefined, comp: CompetitionView, crew: RowerView[]): number {
  if (!trainer) return 0;
  let total = 0;
  for (const e of trainer.effects ?? []) {
    if (!e.ages?.length || !effectApplies(e, comp)) continue;
    total += e.value * crew.filter((r) => e.ages!.includes(r.age)).length;
  }
  return total;
}

/**
 * Trainer part of an entry (engine scoreEntry): per-seat effect × race.trainerScale plus the age
 * bonus per matching rower (× the per-seat factor, trainerScale / seats), each part rounded once.
 */
export function trainerPart(
  race: RaceSpec,
  trainer: TrainerView | undefined,
  comp: CompetitionView,
  crew: RowerView[],
): number {
  const factor = race.seats > 0 ? race.trainerScale / race.seats : 1;
  return (
    Math.round(trainerBonus(trainer, comp) * race.trainerScale) +
    Math.round(trainerAgeBonus(trainer, comp, crew) * factor)
  );
}

/** Base value of a boat in this competition (städtische Boote get the Ereignis modifier). */
export function boatBaseValue(boat: BoatView, comp: CompetitionView): number {
  return Math.max(0, boat.value + (boat.city ? (comp.cityBoatMod ?? 0) : 0));
}

/** Boat part of an entry: own boat, or the loan boat / your best eight (race.fixedBoatValue), × race.boatScale, rounded. */
export function boatPart(race: RaceSpec, boat: BoatView | undefined, comp: CompetitionView): number {
  if (race.class === "ergo") return 0;
  const base = boat && race.class !== "8x" ? boatBaseValue(boat, comp) : (race.fixedBoatValue ?? 0);
  return Math.round(base * race.boatScale);
}

export function needsBoat(race: RaceSpec): boolean {
  return race.class !== "ergo" && race.class !== "8x";
}

/** Eligibility of one rower for a seat, ignoring the mixed rule (checked per crew). */
export function isEligible(rower: RowerView, race: RaceSpec): boolean {
  const ageOk = !race.ages?.length || race.ages.includes(rower.age);
  const genderOk = !race.genders?.length || race.genders.includes(rower.gender);
  return ageOk && genderOk;
}

/** Translated validation messages for a (partial) crew; empty array = valid. */
export function crewProblems(
  race: RaceSpec,
  crew: (RowerView | undefined)[],
  hasBoat: boolean,
  hasCox: boolean,
): string[] {
  const filled = crew.filter((r): r is RowerView => !!r);
  if (filled.length === 0) return [];
  const problems: string[] = [];
  if (filled.length < race.seats) {
    problems.push(t("crew.seatsFree", { count: race.seats - filled.length }));
  }
  if (race.mixed && filled.length === race.seats) {
    const genders = new Set(filled.map((r) => r.gender));
    const ages = new Set(filled.map((r) => r.age));
    if (genders.size < 2) problems.push(t("crew.mixedGender"));
    if (ages.size < 2) problems.push(t("crew.mixedAge"));
  }
  if (needsBoat(race) && !hasBoat && !race.loanBoat) problems.push(t("crew.noBoat"));
  if (race.cox === "required" && !hasCox) problems.push(t("crew.coxMissing"));
  return problems;
}
