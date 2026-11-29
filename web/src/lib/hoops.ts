import type { AgeGroup } from "@/api/types.gen";

/**
 * Physics and difficulty of the Korbwurf mini game. Pure functions, no DOM: lengths are court units
 * (the SVG viewBox, y points down), times are seconds.
 */

export interface Point {
  x: number;
  y: number;
}

/** Throw direction (radians above the horizontal) and power (0..1). */
export interface Aim {
  angle: number;
  power: number;
}

export interface Difficulty {
  /** Slow sway of the aim: amplitude in radians / power and speed in radians per second. */
  driftAngle: number;
  driftPower: number;
  driftSpeed: number;
  /** Fast tremble, as a share of the drift amplitude. */
  shake: number;
  /** Seconds of flight shown before the throw. */
  preview: number;
  /** Opening of the hoop. */
  rimWidth: number;
}

export interface Shot {
  /** Ball positions, FRAME seconds apart. */
  path: Point[];
  hit: boolean;
}

export const COURT = { width: 360, height: 340, floor: 312 };
export const BALL_RADIUS = 10;
/** Right end of the rim; the opening grows to the left with Technik. */
export const RIM = { right: 324, y: 124 };
export const BOARD = { x: 334, top: 62, bottom: 132 };
/**
 * Near, middle and far per age group; the n-th throw of a rower is taken from spot n % 3. Younger
 * rowers stand closer. The near spots need a power of at most 0.37, so everybody can score there
 * (see maxPower).
 */
export const SPOTS: Record<AgeGroup, Point[]> = {
  kinder: [215, 190, 165].map((x) => ({ x, y: 250 })),
  b: [190, 150, 110].map((x) => ({ x, y: 250 })),
  a: [165, 110, 60].map((x) => ({ x, y: 250 })),
};
export const FRAME = 1 / 60;
export const ANGLE = { min: 0.5, max: 1.45 };
/** Where keyboard aiming starts. Practically always misses, so the player has to aim. */
export const DEFAULT_AIM: Aim = { angle: 0.7, power: 0.05 };

const GRAVITY = 900;
const SPEED = { min: 400, max: 760 };
const DRAG = { min: 16, max: 140 };
const STEPS_PER_FRAME = 4;
const MAX_FRAMES = 4 / FRAME;
const BOUNCE = 0.55;

const clamp = (v: number, min: number, max: number) => Math.max(min, Math.min(max, v));
const mix = (a: number, b: number, f: number) => a + (b - a) * f;

/** Difficulty for a Technik value: hardest at 8 and below, easiest at 32 and above. */
export function difficulty(technik: number): Difficulty {
  const skill = clamp((technik - 8) / 24, 0, 1);
  return {
    driftAngle: mix(0.17, 0.02, skill),
    driftPower: mix(0.2, 0.025, skill),
    driftSpeed: mix(3.2, 1.2, skill),
    shake: mix(0.35, 0, skill),
    preview: mix(0.4, 0.85, skill),
    rimWidth: mix(34, 46, skill),
  };
}

/** How far the aim is off at a point in time. Preview and throw both use it. */
export function aimOffset(d: Difficulty, time: number, calm = false): Aim {
  const a = time * d.driftSpeed;
  const shake = calm ? 0 : d.shake;
  return {
    angle: d.driftAngle * (Math.sin(a) + shake * Math.sin(time * 31)),
    power: d.driftPower * (Math.sin(a * 0.73 + 1.3) + shake * Math.sin(time * 37 + 2)),
  };
}

/**
 * The strongest throw for a Kraft value: 0.5 at 7 and below, 1 at 25 and above. Kraft only limits
 * the power; the same pull always gives the same power, so strong rowers are not harder to aim.
 */
export function maxPower(kraft: number): number {
  return mix(0.5, 1, clamp((kraft - 7) / 18, 0, 1));
}

export function clampAim(a: Aim, limit: number): Aim {
  return { angle: clamp(a.angle, ANGLE.min, ANGLE.max), power: clamp(a.power, 0, limit) };
}

/** The swaying aim; the sway cannot exceed the rower's power limit either. */
export function swayingAim(aim: Aim, offset: Aim, limit: number): Aim {
  const a = addAim(aim, offset);
  return { angle: a.angle, power: clamp(a.power, 0, limit) };
}

export function addAim(a: Aim, b: Aim): Aim {
  return { angle: a.angle + b.angle, power: a.power + b.power };
}

/** Aim for pulling the ball back by (dx, dy) like a slingshot; null if the pull is too short. */
export function aimFromDrag(dx: number, dy: number, limit: number): Aim | null {
  const len = Math.hypot(dx, dy);
  if (len < DRAG.min) return null;
  return clampAim({ angle: Math.atan2(dy, -dx), power: (len - DRAG.min) / (DRAG.max - DRAG.min) }, limit);
}

function launch(aim: Aim): Point {
  const speed = mix(SPEED.min, SPEED.max, aim.power);
  return { x: Math.cos(aim.angle) * speed, y: -Math.sin(aim.angle) * speed };
}

/** The free flight of the first `preview` seconds, as dots. */
export function previewPath(aim: Aim, spot: Point, d: Difficulty): Point[] {
  const v = launch(aim);
  const out: Point[] = [];
  for (let t = 0.07; t <= d.preview; t += 0.07) {
    out.push({ x: spot.x + v.x * t, y: spot.y + v.y * t + (GRAVITY * t * t) / 2 });
  }
  return out;
}

/** Simulates a whole throw with fixed time steps. The result only depends on the arguments. */
export function simulateShot(aim: Aim, spot: Point, d: Difficulty): Shot {
  const dt = FRAME / STEPS_PER_FRAME;
  const rimLeft = RIM.right - d.rimWidth;
  // The ball bounces off both ends of the rim and the upper edge of the board.
  const edges: Point[] = [
    { x: rimLeft, y: RIM.y },
    { x: RIM.right, y: RIM.y },
    { x: BOARD.x, y: BOARD.top },
  ];
  const p = { ...spot };
  const v = launch(aim);
  const path: Point[] = [{ ...p }];
  let hit = false;

  for (let frame = 0; frame < MAX_FRAMES; frame++) {
    for (let i = 0; i < STEPS_PER_FRAME; i++) {
      const before = { ...p };
      v.y += GRAVITY * dt;
      p.x += v.x * dt;
      p.y += v.y * dt;

      if (!hit) {
        for (const e of edges) bounceOffPoint(p, v, e);
        const atBoard = p.y > BOARD.top && p.y < BOARD.bottom && before.x < BOARD.x;
        if (atBoard && v.x > 0 && p.x + BALL_RADIUS > BOARD.x) {
          p.x = BOARD.x - BALL_RADIUS;
          v.x *= -BOUNCE;
        }
        if (v.y > 0 && before.y < RIM.y && p.y >= RIM.y && p.x > rimLeft && p.x < RIM.right) {
          hit = true;
          // The net catches the ball.
          p.x = clamp(p.x, rimLeft + BALL_RADIUS, RIM.right - BALL_RADIUS);
          v.x = 0;
          v.y *= 0.4;
        }
      }
    }
    path.push({ ...p });
    if (p.y > COURT.floor - BALL_RADIUS || p.x < -40 || p.x > COURT.width + 40) break;
  }
  return { path, hit };
}

function bounceOffPoint(p: Point, v: Point, e: Point) {
  const dx = p.x - e.x;
  const dy = p.y - e.y;
  const dist = Math.hypot(dx, dy);
  if (dist >= BALL_RADIUS || dist === 0) return;
  const nx = dx / dist;
  const ny = dy / dist;
  p.x = e.x + nx * BALL_RADIUS;
  p.y = e.y + ny * BALL_RADIUS;
  const into = v.x * nx + v.y * ny;
  if (into >= 0) return;
  v.x -= (1 + BOUNCE) * into * nx;
  v.y -= (1 + BOUNCE) * into * ny;
}
