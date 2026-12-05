/**
 * Volleyball (Trainingslager Kassel): pure model of the team mini game. Side view, our team on the
 * left, the hosts on the right. Lengths are court units (the SVG viewBox, y points down), times are
 * seconds. One rally:
 *
 * 1. incoming: the hosts send the ball over the net on a parabola. The player moves the receiver
 *    under it; contact is automatic at arm height. Geschwindigkeit sets how fast the receiver
 *    runs, Technik how far the arms reach. Missed → the ball drops, the rally is lost.
 * 2. pass, set: automatic. A clean pass gives a clean set; a poor pass shrinks the timing window.
 * 3. attack: the attacker jumps; the player taps while the ball is in the hitting window around
 *    the apex (Technik widens the window, Kraft makes the spike faster). Late or early → the ball
 *    floats over as a free ball and the hosts attack again. Far off → into the net, rally lost.
 * 4. defence: the host defender runs to the spike. Too slow → rally won; in time → the hosts
 *    send it back (step 1), unless they make an error (HOST_ERROR, always after MAX_EXCHANGES).
 */

export interface Point {
  x: number;
  y: number;
}

export const COURT = { width: 360, height: 300, floor: 272 };
export const NET = { x: 180, top: 150 };
export const BALL_RADIUS = 9;
export const FRAME = 1 / 60;
/** Downward acceleration in court units per second². */
export const GRAVITY = 520;
/** Our receiver may move between these x. */
export const RECEIVER_RANGE = { min: 18, max: 140 };
/** Ball height where the receiver plays it (forearm pass). */
export const CONTACT_Y = COURT.floor - 34;
export const SETTER = { x: 150, y: COURT.floor - 80 };
/** Where the attacker meets the ball at the top of the jump. */
export const HIT = { x: 160, y: COURT.floor - 190 };
export const DEFENDER_RANGE = { min: 196, max: 344 };
/** After this many returns of the hosts, their next return goes out. */
export const MAX_EXCHANGES = 6;
/** Chance that a return of the hosts goes out anyway. */
export const HOST_ERROR = 0.1;
/** Pause after a decided rally so the result can be seen. */
export const PAUSE = 0.9;

export type Stage = "ready" | "incoming" | "pass" | "set" | "spike" | "freeball" | "over";

/** How a rally ended (for the status line). */
export type Outcome = "dropped" | "net" | "out" | "kill" | "hostError";

/** A parabolic flight from `from` to `to` that takes `duration` seconds. */
export interface Flight {
  from: Point;
  to: Point;
  duration: number;
  /** Initial vertical velocity; y(t) = from.y + vy·t + GRAVITY·t²/2. */
  vy: number;
}

export interface Skills {
  /** Receiver top speed in units per second (Geschwindigkeit). */
  runSpeed: number;
  /** Receiver arm reach in units (Technik). */
  reach: number;
  /** Half width of the attacker's hitting window in seconds (Technik). */
  window: number;
  /** Horizontal spike speed in units per second (Kraft). */
  spikeSpeed: number;
}

export interface RallyState {
  stage: Stage;
  /** Seconds since the current flight started. */
  t: number;
  flight: Flight | null;
  receiverX: number;
  defenderX: number;
  /** Quality of the last pass, 0..1 (1 = perfect). */
  pass: number;
  exchanges: number;
  /** Set when the rally is decided. */
  won: boolean | null;
  outcome: Outcome | null;
  /** Attacker in the air (stage set, around the apex). */
  jumping: boolean;
}

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));

/** Skills of a rally: the receiver's Geschwindigkeit and Technik, the attacker's Technik and Kraft. */
export function skills(
  receiver: { speed: number; technik: number },
  attacker: { technik: number; kraft: number },
  calm = false,
): Skills {
  const ease = calm ? 1.4 : 1;
  return {
    runSpeed: clamp(55 + 5 * receiver.speed, 90, 220),
    reach: clamp(9 + 0.4 * receiver.technik, 12, 24) * (calm ? 1.2 : 1),
    window: clamp(0.03 + 0.0025 * attacker.technik, 0.04, 0.1) * ease,
    spikeSpeed: clamp(170 + 7 * attacker.kraft, 230, 400),
  };
}

export function flight(from: Point, to: Point, duration: number): Flight {
  // to.y = from.y + vy·T + g·T²/2  →  vy = (to.y − from.y − g·T²/2) / T
  const vy = (to.y - from.y - (GRAVITY * duration * duration) / 2) / duration;
  return { from, to, duration, vy };
}

/** The ball at t seconds; the parabola goes on after the flight's end, but never below the floor. */
export function ballAt(f: Flight, t: number): Point {
  return {
    x: f.from.x + ((f.to.x - f.from.x) * t) / f.duration,
    y: Math.min(COURT.floor - BALL_RADIUS, f.from.y + f.vy * t + (GRAVITY * t * t) / 2),
  };
}

/** Seconds after the start when the flight reaches its highest point (may be outside [0, T]). */
export function apexTime(f: Flight): number {
  return -f.vy / GRAVITY;
}

/** Seconds until the descending ball reaches height y, or the flight's end if it never does. */
export function timeAtHeight(f: Flight, y: number): number {
  // GRAVITY/2·t² + vy·t + (from.y − y) = 0, the later root
  const a = GRAVITY / 2;
  const disc = f.vy * f.vy - 4 * a * (f.from.y - y);
  if (disc < 0) return f.duration;
  return Math.min(f.duration, (-f.vy + Math.sqrt(disc)) / (2 * a));
}

/** A ball from the hosts: from somewhere on their side to a landing spot on ours. */
export function hostAttack(rand: () => number, exchanges: number): Flight {
  const from = { x: 230 + rand() * 90, y: COURT.floor - 90 - rand() * 50 };
  const landX = RECEIVER_RANGE.min + 4 + rand() * (RECEIVER_RANGE.max - RECEIVER_RANGE.min - 8);
  // Later returns are a bit faster.
  const duration = Math.max(0.85, 1.35 - 0.1 * exchanges - rand() * 0.3);
  return flight(from, { x: landX, y: COURT.floor - BALL_RADIUS }, duration);
}

export function initialRally(): RallyState {
  return {
    stage: "ready",
    t: 0,
    flight: null,
    receiverX: 90,
    defenderX: 270,
    pass: 1,
    exchanges: 0,
    won: null,
    outcome: null,
    jumping: false,
  };
}

/** Starts the rally (the hosts serve). */
export function serve(s: RallyState, rand: () => number): RallyState {
  if (s.stage !== "ready") return s;
  return { ...s, stage: "incoming", t: 0, flight: hostAttack(rand, 0) };
}

function decide(s: RallyState, won: boolean, outcome: Outcome): RallyState {
  return { ...s, stage: "over", won, outcome, jumping: false };
}

/** Set flight to the hitting point; a poor pass makes it start off-centre and flatter. */
function setFlight(pass: number): Flight {
  const from = { x: SETTER.x + (1 - pass) * 14, y: SETTER.y };
  // The set rises above HIT and comes down through it: HIT is reached after the apex.
  return flight(from, HIT, 0.95);
}

/** The moment the attacker meets the ball best: when the set passes the hitting point. */
export function idealHitTime(f: Flight): number {
  return f.duration;
}

/**
 * The player swings (tap / space) during the set. Returns the new state: a spike, a free ball, or
 * nothing when it is not the time to swing.
 */
export function swing(s: RallyState, sk: Skills, rand: () => number): RallyState {
  if (s.stage !== "set" || !s.flight) return s;
  const window = sk.window * (0.55 + 0.45 * s.pass);
  const err = Math.abs(s.t - idealHitTime(s.flight)) / window; // 0 = perfect, 1 = window edge
  if (err > 2.5) return s; // far too early: the attacker has not jumped yet, ignore
  if (err > 1.6) return decide(s, false, "net");
  if (err > 1) return freeBall(s, rand);
  // A spike: aimed where the defender is least likely to get to; timing error scatters and slows it.
  const from = { x: HIT.x + 6, y: HIT.y };
  const speed = sk.spikeSpeed * (1 - 0.3 * err);
  const aim = bestTarget(from.x, speed, s.defenderX, s.exchanges);
  const landX = aim + (rand() - 0.5) * 90 * err;
  const duration = Math.abs(landX - from.x) / speed;
  return {
    ...s,
    stage: "spike",
    t: 0,
    jumping: false,
    flight: flight(from, { x: landX, y: COURT.floor - BALL_RADIUS }, duration),
  };
}

/** Spike targets on the hosts' side. */
const TARGETS = [236, 262, 300, 336];
/** The host defender reacts after this many seconds, then runs at defenderSpeed. */
const REACTION = 0.2;
const DEFENDER_REACH = 18;

export function defenderSpeed(exchanges: number): number {
  return 110 + 15 * exchanges;
}

/** The target the defender misses by the most: distance left after running for the flight time. */
function bestTarget(fromX: number, speed: number, defenderX: number, exchanges: number): number {
  let best = TARGETS[0];
  let bestGap = -Infinity;
  for (const x of TARGETS) {
    const time = Math.abs(x - fromX) / speed;
    const gap = Math.abs(x - defenderX) - Math.max(0, time - REACTION) * defenderSpeed(exchanges);
    if (gap > bestGap) {
      best = x;
      bestGap = gap;
    }
  }
  return best;
}

/** A ball the attacker did not hit cleanly floats over to the hosts. */
function freeBall(s: RallyState, rand: () => number): RallyState {
  const from = s.flight ? ballAt(s.flight, s.t) : HIT;
  const to = { x: 230 + rand() * 100, y: COURT.floor - 120 };
  return { ...s, stage: "freeball", t: 0, jumping: false, flight: flight(from, to, 1.0) };
}

/**
 * Advances the rally by dt seconds. targetX is where the player wants the receiver (pointer or
 * keys), or null to stand still.
 */
export function step(s: RallyState, dt: number, targetX: number | null, sk: Skills, rand: () => number): RallyState {
  if (s.stage === "ready" || s.stage === "over" || !s.flight) return s;
  const t = s.t + dt;
  const f = s.flight;
  let next: RallyState = { ...s, t };

  // The receiver runs towards the target with limited speed.
  if (targetX !== null && (s.stage === "incoming" || s.stage === "freeball")) {
    const want = clamp(targetX, RECEIVER_RANGE.min, RECEIVER_RANGE.max);
    const d = want - s.receiverX;
    const move = Math.sign(d) * Math.min(Math.abs(d), sk.runSpeed * dt);
    next.receiverX = s.receiverX + move;
  }

  switch (s.stage) {
    case "incoming": {
      const contact = timeAtHeight(f, CONTACT_Y);
      if (t < contact) return next;
      const ball = ballAt(f, contact);
      const dist = Math.abs(ball.x - next.receiverX);
      if (dist > sk.reach) {
        // Missed: let the ball drop to the floor first.
        return t >= f.duration ? decide(next, false, "dropped") : next;
      }
      const pass = 1 - dist / sk.reach;
      return { ...next, stage: "pass", t: 0, pass, flight: flight(ball, SETTER, 0.75 - 0.15 * pass) };
    }
    case "pass":
      if (t < f.duration) return next;
      return { ...next, stage: "set", t: 0, flight: setFlight(s.pass) };
    case "set": {
      const window = sk.window * (0.55 + 0.45 * s.pass);
      next.jumping = t > idealHitTime(f) - 0.35;
      // No swing in time: the ball drops behind the attacker and floats over as a free ball.
      if (t > idealHitTime(f) + window * 1.6) return freeBall(next, rand);
      return next;
    }
    case "spike": {
      // The defender runs to the landing spot after a short reaction time.
      const landX = f.to.x;
      if (t > REACTION) {
        const d = landX - s.defenderX;
        const run = Math.min(Math.abs(d), defenderSpeed(s.exchanges) * dt);
        next.defenderX = clamp(s.defenderX + Math.sign(d) * run, DEFENDER_RANGE.min, DEFENDER_RANGE.max);
      }
      // Net: the ball crosses the net plane in this frame below the top of the net.
      const prev = ballAt(f, s.t);
      const ball = ballAt(f, t);
      if (prev.x < NET.x && ball.x >= NET.x) {
        const y = prev.y + ((ball.y - prev.y) * (NET.x - prev.x)) / (ball.x - prev.x);
        if (y > NET.top - BALL_RADIUS) return decide(next, false, "net");
      }
      if (t < f.duration) return next;
      if (landX > COURT.width - 10) return decide(next, false, "out");
      if (Math.abs(landX - next.defenderX) > DEFENDER_REACH) return decide(next, true, "kill");
      return hostReturn(next, rand);
    }
    case "freeball": {
      // The defender runs under the free ball.
      const d = f.to.x - s.defenderX;
      next.defenderX = clamp(
        s.defenderX + Math.sign(d) * Math.min(Math.abs(d), 160 * dt),
        DEFENDER_RANGE.min,
        DEFENDER_RANGE.max,
      );
      if (t < f.duration) return next;
      return hostReturn(next, rand);
    }
  }
  return next;
}

/** The hosts play the ball back, or make an error (always after MAX_EXCHANGES returns). */
function hostReturn(s: RallyState, rand: () => number): RallyState {
  if (s.exchanges >= MAX_EXCHANGES || rand() < HOST_ERROR) return decide(s, true, "hostError");
  const exchanges = s.exchanges + 1;
  // The defender gets back into position somewhere on the court.
  const defenderX = 230 + rand() * 90;
  return { ...s, stage: "incoming", t: 0, exchanges, defenderX, flight: hostAttack(rand, exchanges) };
}

/** Where the ball is now (or at rest before the serve). */
export function ballPosition(s: RallyState): Point {
  if (!s.flight) return { x: 290, y: COURT.floor - 110 };
  return ballAt(s.flight, s.t);
}

/** Where the incoming ball will be played: shown as a shadow on the floor. */
export function landingHint(s: RallyState): number | null {
  if (s.stage !== "incoming" || !s.flight) return null;
  return ballAt(s.flight, timeAtHeight(s.flight, CONTACT_Y)).x;
}

/** Rotation: the receiver and the attacker of rally i (indices into the team). */
export function rotation(rally: number, teamSize: number): { receiver: number; attacker: number } {
  const n = Math.max(1, teamSize);
  return { receiver: rally % n, attacker: (rally + Math.floor(n / 2)) % n };
}
