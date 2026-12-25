/**
 * Lane keeper: the waiting-room game. A single scull, seen from above, rows to the right through a
 * buoyed lane that winds, narrows and gets faster. The player only steers; crosswind gusts push the
 * boat sideways and driftwood or swans lie in the lane. Touching anything earns an umpire's warning,
 * the third contact ends the run. This module holds only the state and its update; drawing lives in
 * laneKeeperDraw.ts. World units are logical pixels of a WORLD-sized canvas, y grows down.
 */

/** The water lies between the two banks. */
export const WORLD = { width: 560, height: 250, top: 38, bottom: 240 } as const;
/** Fixed screen x of the boat's centre. */
export const BOAT_X = 120;
export const PX_PER_M = 26;
/** Contacts until the umpire ends the run. */
export const MAX_CONTACTS = 3;
/** How long the red flag is shown before the game-over overlay, in seconds. */
export const OUT_SECONDS = 0.9;
export const BUOY_GAP = 44;

export const HULL = { length: 88, width: 9 } as const;
const HULL_POINTS = [-0.45, -0.2, 0, 0.2, 0.45].map((k) => k * HULL.length);
const MIDDLE = (WORLD.top + WORLD.bottom) / 2;

/** Sideways acceleration at full steering, px/s². */
const STEER = 560;
/** Water resistance against sideways drift, 1/s. */
const DRAG = 2.4;
const LANE = { startHalf: 52, endHalf: 38, swing: 42, fullAtM: 350 } as const;
/** After a contact the boat cannot be warned again for this long, in seconds. */
const GRACE = 1.6;
/** Share of the speed kept after a contact, and how fast it comes back, px/s². */
const CONTACT_SPEED = 0.55;
const RECOVERY = 70;
const WIND = { fromM: 50, force: 170, seconds: 1.8 } as const;
const OBSTACLES_FROM_M = 80;

export type ObstacleKind = "driftwood" | "swan";

export interface Obstacle {
  kind: ObstacleKind;
  /** Position along the course, px. */
  at: number;
  y: number;
  r: number;
  hit: boolean;
}

export interface LaneState {
  /** Seconds since the start. */
  t: number;
  /** Distance rowed, px. */
  dist: number;
  /** Boat speed along the course, px/s. */
  speed: number;
  y: number;
  vy: number;
  /** Steering of the last step, -1 (up) to 1 (down). */
  steer: number;
  /** Random phases of the two waves that shape the lane. */
  phases: [number, number];
  /** Current crosswind, -1 (upwards) to 1 (downwards). */
  wind: number;
  gust: { dir: -1 | 1; left: number } | null;
  /** Seconds until the next gust. */
  nextGust: number;
  obstacles: Obstacle[];
  /** Course position of the next obstacle, px. */
  nextObstacle: number;
  contacts: number;
  /** Seconds left without further warnings. */
  grace: number;
  /** Seconds since the disqualification, or null while racing. */
  out: number | null;
}

export interface Tuning {
  startSpeed: number;
  accel: number;
  maxSpeed: number;
}

export const NORMAL: Tuning = { startSpeed: 130, accel: 2.6, maxSpeed: 310 };
/** prefers-reduced-motion: slower scroll and a gentler speed-up. */
export const CALM: Tuning = { startSpeed: 105, accel: 1.6, maxSpeed: 220 };

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));

export function newRun(tuning: Tuning, rnd: () => number): LaneState {
  return {
    t: 0,
    dist: 0,
    speed: tuning.startSpeed,
    y: MIDDLE,
    vy: 0,
    steer: 0,
    phases: [rnd() * Math.PI * 2, rnd() * Math.PI * 2],
    wind: 0,
    gust: null,
    nextGust: 2,
    obstacles: [],
    nextObstacle: OBSTACLES_FROM_M * PX_PER_M,
    contacts: 0,
    grace: 0,
    out: null,
  };
}

export const metres = (s: LaneState) => Math.floor(s.dist / PX_PER_M);

/** Centre line and half width of the lane at a course position; it starts wide and straight. */
export function laneAt(s: Pick<LaneState, "phases">, at: number): { y: number; half: number } {
  const k = clamp(at / (LANE.fullAtM * PX_PER_M), 0, 1);
  // The bends fade in over the first metres, then keep growing with the distance.
  const swing = LANE.swing * clamp((at - 150) / 600, 0, 1) * (0.55 + 0.45 * k);
  const wave = 0.65 * Math.sin(at / 170 + s.phases[0]) + 0.35 * Math.sin(at / 95 + s.phases[1]);
  return { y: MIDDLE + swing * wave, half: LANE.startHalf + (LANE.endHalf - LANE.startHalf) * k };
}

/** Steering that brings the boat to a height without overshooting (pointer control). */
export function steerTowards(s: LaneState, y: number): number {
  return clamp((y - s.y - s.vy * 0.22) / 18, -1, 1);
}

/** Heading of the boat in radians, positive towards the lower bank. */
export const heading = (s: LaneState) => clamp(Math.atan2(s.vy, s.speed), -0.45, 0.45);

/** Advances the run by dt seconds. steer is -1 (up) to 1 (down); rnd returns values in [0, 1). */
export function step(s: LaneState, dt: number, steer: number, tuning: Tuning, rnd: () => number): void {
  if (s.out !== null) {
    s.out += dt;
    return;
  }
  s.t += dt;
  s.steer = clamp(steer, -1, 1);
  const cruise = Math.min(tuning.maxSpeed, tuning.startSpeed + tuning.accel * s.t);
  s.speed = Math.min(cruise, s.speed + RECOVERY * dt);
  s.dist += s.speed * dt;

  blow(s, dt, rnd);
  s.vy += (s.steer * STEER + s.wind * WIND.force - s.vy * DRAG) * dt;
  s.y = clamp(s.y + s.vy * dt, WORLD.top + 6, WORLD.bottom - 6);

  s.obstacles = s.obstacles.filter((o) => o.at > s.dist - BOAT_X - 40);
  if (s.dist + WORLD.width > s.nextObstacle) spawn(s, rnd);

  s.grace = Math.max(0, s.grace - dt);
  if (s.grace === 0) checkContact(s);
}

function blow(s: LaneState, dt: number, rnd: () => number): void {
  if (s.gust) {
    s.gust.left -= dt;
    if (s.gust.left <= 0) s.gust = null;
  } else if (metres(s) >= WIND.fromM) {
    s.nextGust -= dt;
    if (s.nextGust <= 0) {
      s.gust = { dir: rnd() < 0.5 ? -1 : 1, left: WIND.seconds };
      s.nextGust = 2.5 + rnd() * 3.5;
    }
  }
  // Gusts swell and fade instead of switching on at once.
  s.wind += ((s.gust?.dir ?? 0) - s.wind) * Math.min(1, dt * 3);
}

function spawn(s: LaneState, rnd: () => number): void {
  const at = s.nextObstacle;
  const lane = laneAt(s, at);
  const side = rnd() < 0.5 ? -1 : 1;
  // Close enough to the middle that the boat must give way, but always with one wider side.
  const y = lane.y + side * lane.half * (0.12 + rnd() * 0.25);
  s.obstacles.push({ kind: rnd() < 0.5 ? "driftwood" : "swan", at, y, r: 9, hit: false });
  s.nextObstacle = at + 420 + rnd() * 520;
}

function checkContact(s: LaneState): void {
  const slope = Math.tan(heading(s));
  const reach = HULL.width / 2;
  for (const dx of HULL_POINTS) {
    const y = s.y + dx * slope;
    const at = s.dist + dx;
    const lane = laneAt(s, at);
    if (Math.abs(y - lane.y) + reach > lane.half) {
      // Push off the buoy line, back towards the middle of the lane.
      s.vy = Math.sign(lane.y - y) * 70;
      contact(s);
      return;
    }
    const o = s.obstacles.find((it) => !it.hit && Math.hypot(it.at - at, it.y - y) < it.r + reach - 1);
    if (o) {
      o.hit = true;
      contact(s);
      return;
    }
  }
}

function contact(s: LaneState): void {
  s.contacts++;
  s.speed *= CONTACT_SPEED;
  s.grace = GRACE;
  if (s.contacts >= MAX_CONTACTS) s.out = 0;
}
