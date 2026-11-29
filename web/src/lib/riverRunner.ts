/**
 * River runner: a one-button waiting-room game. A single sculler rows downstream (to the right),
 * the river scrolls by and gets faster. Low obstacles are hopped over with a power stroke, low
 * bridges are passed lying flat. This module holds only the state and its update; drawing lives
 * in riverRunnerDraw.ts. World units are logical pixels of a WORLD-sized canvas, y grows down.
 */

export const WORLD = { width: 560, height: 210, water: 150 } as const;
/** Fixed screen x of the sculler's seat. */
export const BOAT_X = 130;
export const PX_PER_M = 40;
/** How long the capsize is shown before the game-over overlay, in seconds. */
export const CRASH_SECONDS = 0.9;

const GRAVITY = 1700;
const HOP_SPEED = 540;
/** Extra gravity factor while ducking in the air (drops back onto the water quickly). */
const FAST_FALL = 3.2;
/** A hop pressed this long before touching down still happens on landing, in seconds. */
const HOP_BUFFER = 0.12;
/** Clear height under a bridge: lying flat fits, sitting upright does not. */
export const BRIDGE_GAP = 30;

export type ObstacleKind = "buoy" | "driftwood" | "swan" | "motorboat" | "bridge" | "wake";

interface Spec {
  w: number;
  h: number;
  /** First appears after this many metres. */
  fromM: number;
  weight: number;
  /** Own speed towards the sculler on top of the river scroll, px/s. */
  drift: number;
}

const SPECS: Record<ObstacleKind, Spec> = {
  buoy: { w: 18, h: 22, fromM: 0, weight: 3, drift: 0 },
  driftwood: { w: 56, h: 10, fromM: 0, weight: 3, drift: 0 },
  bridge: { w: 70, h: 0, fromM: 40, weight: 2, drift: 0 },
  swan: { w: 36, h: 30, fromM: 60, weight: 2, drift: 25 },
  motorboat: { w: 60, h: 24, fromM: 120, weight: 2, drift: 0 },
  // Bow wave of an eight passing the other way in the far lane.
  wake: { w: 30, h: 16, fromM: 200, weight: 2, drift: 80 },
};

export interface Obstacle {
  kind: ObstacleKind;
  /** Left edge. */
  x: number;
  w: number;
  h: number;
  drift: number;
}

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface RunnerState {
  /** Seconds since the start. */
  t: number;
  /** Distance rowed, px. */
  dist: number;
  /** River scroll speed, px/s. */
  speed: number;
  /** Height of the boat above the water (>= 0). */
  lift: number;
  vy: number;
  ducking: boolean;
  /** Seconds left in which a hop press is still pending. */
  hopQueued: number;
  obstacles: Obstacle[];
  /** Distance left until the next obstacle appears, px. */
  nextGap: number;
  /** x of the eight in the far lane (decoration that comes with a wake), or null. */
  eightX: number | null;
  /** Seconds since capsizing, or null while afloat. */
  crash: number | null;
}

export interface Tuning {
  startSpeed: number;
  accel: number;
  maxSpeed: number;
}

export const NORMAL: Tuning = { startSpeed: 230, accel: 5, maxSpeed: 520 };
/** prefers-reduced-motion: slower scroll and a gentler speed-up. */
export const CALM: Tuning = { startSpeed: 190, accel: 3, maxSpeed: 400 };

export function newRun(tuning: Tuning): RunnerState {
  return {
    t: 0,
    dist: 0,
    speed: tuning.startSpeed,
    lift: 0,
    vy: 0,
    ducking: false,
    hopQueued: 0,
    obstacles: [],
    nextGap: WORLD.width * 0.6,
    eightX: null,
    crash: null,
  };
}

export const metres = (s: RunnerState) => Math.floor(s.dist / PX_PER_M);

/** Power stroke: hops if afloat, otherwise remembers the press for a moment. */
export function hop(s: RunnerState): void {
  if (s.crash === null) s.hopQueued = HOP_BUFFER;
}

/** Advances the run by dt seconds. rnd returns values in [0, 1). */
export function step(s: RunnerState, dt: number, duck: boolean, tuning: Tuning, rnd: () => number): void {
  if (s.crash !== null) {
    s.crash += dt;
    return;
  }
  s.t += dt;
  s.speed = Math.min(tuning.maxSpeed, tuning.startSpeed + tuning.accel * s.t);
  s.dist += s.speed * dt;

  // Sculler: hop, fall, duck.
  s.hopQueued = Math.max(0, s.hopQueued - dt);
  const onWater = s.lift === 0;
  s.ducking = duck && onWater;
  if (onWater && s.hopQueued > 0 && !duck) {
    s.vy = HOP_SPEED;
    s.hopQueued = 0;
  }
  if (!onWater || s.vy > 0) {
    s.vy -= GRAVITY * (duck ? FAST_FALL : 1) * dt;
    s.lift = Math.max(0, s.lift + s.vy * dt);
    if (s.lift === 0) s.vy = 0;
  }

  // Obstacles.
  for (const o of s.obstacles) o.x -= (s.speed + o.drift) * dt;
  s.obstacles = s.obstacles.filter((o) => o.x + o.w > -40);
  if (s.eightX !== null) {
    s.eightX -= (s.speed + 140) * dt;
    if (s.eightX < -160) s.eightX = null;
  }
  s.nextGap -= s.speed * dt;
  if (s.nextGap <= 0) spawn(s, rnd);

  if (collides(s)) s.crash = 0;
}

function spawn(s: RunnerState, rnd: () => number): void {
  const m = metres(s);
  const open = (Object.keys(SPECS) as ObstacleKind[]).filter((k) => SPECS[k].fromM <= m);
  const total = open.reduce((sum, k) => sum + SPECS[k].weight, 0);
  let pick = rnd() * total;
  const kind = open.find((k) => (pick -= SPECS[k].weight) < 0) ?? "buoy";
  const spec = SPECS[kind];
  s.obstacles.push({ kind, x: WORLD.width + 10, w: spec.w, h: spec.h, drift: spec.drift });
  if (kind === "wake") s.eightX = WORLD.width + 120;
  // At least one hop (about 0.64 s of travel) plus room to react fits between two obstacles.
  s.nextGap = spec.w + 90 + s.speed * (0.75 + rnd() * 0.9);
}

/** The sculler's hit boxes: hull and rower (upright or lying back towards the bow). */
export function playerBoxes(s: RunnerState): Box[] {
  const y = WORLD.water - s.lift;
  const hull = { x: BOAT_X - 24, y: y - 6, w: 48, h: 8 };
  const body = s.ducking ? { x: BOAT_X - 4, y: y - 18, w: 30, h: 12 } : { x: BOAT_X - 7, y: y - 44, w: 14, h: 38 };
  return [hull, body];
}

export function obstacleBox(o: Obstacle): Box {
  if (o.kind === "bridge") return { x: o.x, y: -100, w: o.w, h: 100 + WORLD.water - BRIDGE_GAP };
  return { x: o.x, y: WORLD.water - o.h, w: o.w, h: o.h };
}

/** Boxes are shrunk a little so that near misses count as misses. */
const SLACK = 2;

function overlap(a: Box, b: Box): boolean {
  return (
    a.x + SLACK < b.x + b.w - SLACK &&
    b.x + SLACK < a.x + a.w - SLACK &&
    a.y + SLACK < b.y + b.h - SLACK &&
    b.y + SLACK < a.y + a.h - SLACK
  );
}

function collides(s: RunnerState): boolean {
  const mine = playerBoxes(s);
  return s.obstacles.some((o) => {
    const box = obstacleBox(o);
    return mine.some((p) => overlap(p, box));
  });
}
