import {
  BOAT_X,
  BUOY_GAP,
  heading,
  HULL,
  laneAt,
  MAX_CONTACTS,
  WORLD,
  type LaneState,
  type Obstacle,
} from "@/lib/laneKeeper";

/** Palette from index.css (canvas cannot read CSS variables cheaply every frame). */
const C = {
  ink: "#1b2a41",
  navy: "#1f3a5f",
  cream: "#fdf6e3",
  sun: "#f3c431",
  red: "#c2412d",
  leaf: "#5f9a41",
  leafDark: "#4f8f32",
  wood: "#8a5a33",
  skin: "#f2c9a0",
};
type Ctx = CanvasRenderingContext2D;

export interface HudText {
  distance: string;
  best: string;
}

/** Draws one frame. ctx must already be scaled to world units. */
export function drawLane(ctx: Ctx, s: LaneState, hud: HudText): void {
  ctx.lineJoin = "round";
  ctx.lineCap = "round";
  drawWater(ctx, s);
  drawBuoys(ctx, s);
  for (const o of s.obstacles) drawObstacle(ctx, o, BOAT_X + o.at - s.dist, s.t);
  drawBoat(ctx, s);
  drawWind(ctx, s);
  drawBanks(ctx, s.dist);
  drawHud(ctx, s, hud);
}

function outline(ctx: Ctx, width = 2) {
  ctx.strokeStyle = C.ink;
  ctx.lineWidth = width;
  ctx.stroke();
}

function disc(ctx: Ctx, x: number, y: number, r: number, fill: string, line = 1.5) {
  ctx.beginPath();
  ctx.arc(x, y, r, 0, Math.PI * 2);
  ctx.fillStyle = fill;
  ctx.fill();
  outline(ctx, line);
}

function drawWater(ctx: Ctx, s: LaneState) {
  ctx.fillStyle = "#2f7fbf";
  ctx.fillRect(0, 0, WORLD.width, WORLD.height);

  // The own lane is lighter than the water around it.
  ctx.beginPath();
  for (let x = -10; x <= WORLD.width + 10; x += 10) {
    const lane = laneAt(s, s.dist + x - BOAT_X);
    ctx.lineTo(x, lane.y - lane.half);
  }
  for (let x = WORLD.width + 10; x >= -10; x -= 10) {
    const lane = laneAt(s, s.dist + x - BOAT_X);
    ctx.lineTo(x, lane.y + lane.half);
  }
  ctx.closePath();
  ctx.fillStyle = "#5aa6dc";
  ctx.fill();

  ctx.strokeStyle = "rgba(255,255,255,0.3)";
  ctx.lineWidth = 2;
  ctx.setLineDash([16, 54]);
  for (let i = 0; i < 6; i++) {
    const y = WORLD.top + 20 + i * 32;
    ctx.lineDashOffset = (s.dist + i * 29) % 70;
    ctx.beginPath();
    ctx.moveTo(0, y);
    ctx.lineTo(WORLD.width, y);
    ctx.stroke();
  }
  ctx.setLineDash([]);
}

function drawBuoys(ctx: Ctx, s: LaneState) {
  const first = Math.floor((s.dist - BOAT_X) / BUOY_GAP);
  const last = Math.ceil((s.dist - BOAT_X + WORLD.width) / BUOY_GAP);
  for (let i = first; i <= last; i++) {
    const at = i * BUOY_GAP;
    const lane = laneAt(s, at);
    for (const side of [-1, 1]) {
      disc(ctx, BOAT_X + at - s.dist, lane.y + side * lane.half, 4.5, i % 5 === 0 ? C.red : C.sun);
    }
  }
}

function drawObstacle(ctx: Ctx, o: Obstacle, x: number, t: number) {
  ctx.save();
  ctx.translate(x, o.y);
  ctx.rotate(Math.sin(t * 1.5 + o.at) * 0.15);
  if (o.hit) ctx.globalAlpha = 0.5;
  if (o.kind === "driftwood") {
    ctx.rotate(0.9);
    ctx.beginPath();
    ctx.roundRect(-14, -5, 28, 10, 5);
    ctx.fillStyle = C.wood;
    ctx.fill();
    outline(ctx);
    ctx.beginPath();
    ctx.moveTo(4, -5);
    ctx.lineTo(9, -11);
    ctx.moveTo(-8, 0);
    ctx.lineTo(3, 0);
    outline(ctx, 1.5);
  } else {
    // Swan from above, swimming towards the boat.
    ctx.beginPath();
    ctx.moveTo(14, 0);
    ctx.quadraticCurveTo(4, -11, -7, -5);
    ctx.quadraticCurveTo(-10, 0, -7, 5);
    ctx.quadraticCurveTo(4, 11, 14, 0);
    ctx.fillStyle = "#fff";
    ctx.fill();
    outline(ctx, 1.5);
    ctx.beginPath();
    ctx.moveTo(-6, 0);
    ctx.lineTo(-13, 0);
    outline(ctx, 5);
    ctx.strokeStyle = "#fff";
    ctx.lineWidth = 2.5;
    ctx.stroke();
    ctx.beginPath();
    ctx.moveTo(-15, -2);
    ctx.lineTo(-20, 0);
    ctx.lineTo(-15, 2);
    ctx.closePath();
    ctx.fillStyle = "#f5a524";
    ctx.fill();
    outline(ctx, 1);
  }
  ctx.restore();
}

/** Single scull from above: bow to the right, the rower faces the stern. */
function drawBoat(ctx: Ctx, s: LaneState) {
  const racing = s.out === null;
  const half = HULL.length / 2;
  ctx.save();
  ctx.translate(BOAT_X, s.y);
  ctx.rotate(heading(s));
  // Blink while no further warning can happen.
  if (racing && s.grace > 0 && Math.floor(s.grace * 8) % 2 === 1) ctx.globalAlpha = 0.55;

  // Wake.
  ctx.strokeStyle = "rgba(255,255,255,0.55)";
  ctx.lineWidth = 2;
  ctx.beginPath();
  ctx.moveTo(-half - 4, -2);
  ctx.lineTo(-half - 28, -7);
  ctx.moveTo(-half - 4, 2);
  ctx.lineTo(-half - 28, 7);
  ctx.stroke();

  // Oars: from the catch (blades towards the bow) to the finish (towards the stern). The outer
  // oar of a turn sweeps wider, as it does when a sculler steers.
  const phase = racing ? Math.sin(s.t * (5 + s.speed / 90)) : 0;
  for (const side of [-1, 1]) {
    const pull = 1 - side * s.steer * 0.35;
    const angle = phase * 0.6 * pull;
    const bx = 2 + Math.sin(angle) * 27;
    const by = side * (5 + Math.cos(angle) * 25);
    ctx.beginPath();
    ctx.moveTo(-3 - Math.sin(angle) * 6, side * 2);
    ctx.lineTo(bx, by);
    outline(ctx, 2);
    ctx.beginPath();
    ctx.ellipse(bx, by, 3, 6, -side * angle, 0, Math.PI * 2);
    ctx.fillStyle = C.red;
    ctx.fill();
    outline(ctx, 1.2);
  }

  ctx.beginPath();
  ctx.moveTo(half, 0);
  ctx.quadraticCurveTo(0, -HULL.width, -half, 0);
  ctx.quadraticCurveTo(0, HULL.width, half, 0);
  ctx.closePath();
  ctx.fillStyle = C.sun;
  ctx.fill();
  outline(ctx);

  // Rower: legs towards the stern, body swinging with the stroke.
  const seat = 2 - phase * 4;
  ctx.beginPath();
  ctx.moveTo(seat, -2);
  ctx.lineTo(-15, -2);
  ctx.moveTo(seat, 2);
  ctx.lineTo(-15, 2);
  outline(ctx, 2);
  ctx.beginPath();
  ctx.ellipse(seat + 2, 0, 5, 7, 0, 0, Math.PI * 2);
  ctx.fillStyle = C.navy;
  ctx.fill();
  outline(ctx, 1.5);
  disc(ctx, seat, 0, 4, C.skin);
  ctx.restore();
}

/** Streaks across the water show a gust before it moves the boat much. */
function drawWind(ctx: Ctx, s: LaneState) {
  const strength = Math.abs(s.wind);
  if (strength < 0.05) return;
  const span = WORLD.bottom - WORLD.top;
  const dir = Math.sign(s.wind);
  ctx.strokeStyle = `rgba(255,255,255,${0.75 * strength})`;
  ctx.lineWidth = 2;
  ctx.beginPath();
  for (let i = 0; i < 12; i++) {
    const run = (s.t * 190 + i * 71) % span;
    const y = dir > 0 ? WORLD.top + run : WORLD.bottom - run;
    const x = 24 + i * 47;
    ctx.moveTo(x, y - dir * 24);
    ctx.lineTo(x, y);
    // Arrow head: which way the wind pushes must be readable in a still frame, too.
    ctx.moveTo(x - 4, y - dir * 5);
    ctx.lineTo(x, y);
    ctx.lineTo(x + 4, y - dir * 5);
  }
  ctx.stroke();
}

function drawBanks(ctx: Ctx, dist: number) {
  ctx.fillStyle = C.leaf;
  ctx.fillRect(0, 0, WORLD.width, WORLD.top);
  ctx.fillRect(0, WORLD.bottom, WORLD.width, WORLD.height - WORLD.bottom);
  ctx.beginPath();
  ctx.moveTo(0, WORLD.top);
  ctx.lineTo(WORLD.width, WORLD.top);
  ctx.moveTo(0, WORLD.bottom);
  ctx.lineTo(WORLD.width, WORLD.bottom);
  outline(ctx);
  // Bushes, with the banks scrolling at the speed of the course.
  const shift = dist % 140;
  for (let x = -shift; x < WORLD.width + 40; x += 140) {
    disc(ctx, x + 20, 8, 12, C.leafDark);
    disc(ctx, x + 36, 12, 9, C.leafDark);
    disc(ctx, x + 90, WORLD.height, 7, C.leafDark);
  }
}

function drawHud(ctx: Ctx, s: LaneState, hud: HudText) {
  // Light plate, so that the bushes do not run through the text.
  ctx.beginPath();
  ctx.roundRect(WORLD.width - 302, 4, 296, 29, 8);
  ctx.fillStyle = C.cream;
  ctx.fill();
  outline(ctx, 1.5);

  ctx.textBaseline = "middle";
  ctx.textAlign = "right";
  ctx.fillStyle = C.ink;
  ctx.font = "italic 800 27px 'Barlow Condensed', 'Arial Narrow', sans-serif";
  ctx.fillText(hud.distance, WORLD.width - 14, 20);
  ctx.font = "700 19px 'Barlow Condensed', 'Arial Narrow', sans-serif";
  ctx.fillStyle = C.navy;
  ctx.fillText(hud.best, WORLD.width - 98, 20);

  // The umpire's flags: one per contact, the last one is the disqualification.
  for (let i = 0; i < MAX_CONTACTS; i++) {
    const x = WORLD.width - 290 + i * 24;
    ctx.beginPath();
    ctx.moveTo(x, 9);
    ctx.lineTo(x, 29);
    outline(ctx, 2);
    ctx.beginPath();
    ctx.rect(x, 9, 15, 11);
    ctx.fillStyle = i >= s.contacts ? "rgba(27,42,65,0.08)" : i === MAX_CONTACTS - 1 ? C.red : C.sun;
    ctx.fill();
    outline(ctx, 1.5);
  }
}
