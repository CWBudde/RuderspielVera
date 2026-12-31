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
  leafLight: "#7db656",
  sand: "#e6cf9a",
  wood: "#8a5a33",
  woodLight: "#b98350",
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
  drawPuddles(ctx, s);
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
  // Shallow water along the banks.
  ctx.fillStyle = "rgba(140,205,225,0.11)";
  for (const depth of [9, 18]) {
    ctx.fillRect(0, WORLD.top, WORLD.width, depth);
    ctx.fillRect(0, WORLD.bottom - depth, WORLD.width, depth);
  }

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

  // Ripples: short waves of two sizes that pass by with the course.
  ctx.strokeStyle = "rgba(255,255,255,0.32)";
  ctx.lineWidth = 1.6;
  ctx.beginPath();
  for (let i = 0; i < 6; i++) {
    const y = WORLD.top + 20 + i * 32;
    const gap = 118;
    const size = i % 2 === 0 ? 9 : 6;
    for (let x = -((s.dist + i * 47) % gap) - 20; x < WORLD.width + 20; x += gap) {
      ctx.moveTo(x, y);
      ctx.quadraticCurveTo(x + size / 2, y - 4, x + size, y);
      ctx.quadraticCurveTo(x + size * 1.5, y + 4, x + size * 2, y);
    }
  }
  ctx.stroke();
}

/** The rings the blades leave behind at the end of each stroke. */
function drawPuddles(ctx: Ctx, s: LaneState) {
  if (s.out !== null || s.t < 0.5) return;
  const rate = strokeRate(s);
  // The finish is where sin(t * rate) = -1.
  const turn = Math.PI * 2;
  const since = ((((s.t * rate - turn * 0.75) % turn) + turn) % turn) / rate;
  const fade = 1 - since / (turn / rate);
  const x = BOAT_X - 14 - since * s.speed;
  ctx.strokeStyle = `rgba(255,255,255,${0.6 * fade})`;
  ctx.lineWidth = 1.5;
  for (const side of [-1, 1]) {
    ctx.beginPath();
    ctx.ellipse(x, s.y + side * 26, 4 + since * 9, 3 + since * 6, 0, 0, turn);
    ctx.stroke();
  }
}

function drawBuoys(ctx: Ctx, s: LaneState) {
  const first = Math.floor((s.dist - BOAT_X) / BUOY_GAP);
  const last = Math.ceil((s.dist - BOAT_X + WORLD.width) / BUOY_GAP);
  for (const side of [-1, 1]) {
    // The line that holds the buoys.
    ctx.beginPath();
    for (let i = first; i <= last; i++) {
      const lane = laneAt(s, i * BUOY_GAP);
      ctx.lineTo(BOAT_X + i * BUOY_GAP - s.dist, lane.y + side * lane.half);
    }
    ctx.strokeStyle = "rgba(27,42,65,0.35)";
    ctx.lineWidth = 1.2;
    ctx.stroke();
    for (let i = first; i <= last; i++) {
      const at = i * BUOY_GAP;
      const lane = laneAt(s, at);
      const x = BOAT_X + at - s.dist;
      const y = lane.y + side * lane.half;
      ctx.beginPath();
      ctx.arc(x, y, 7, 0, Math.PI * 2);
      ctx.fillStyle = "rgba(255,255,255,0.3)";
      ctx.fill();
      disc(ctx, x, y, 4.5, i % 5 === 0 ? C.red : C.sun);
      ctx.beginPath();
      ctx.arc(x - 1.3, y - 1.4, 1.2, 0, Math.PI * 2);
      ctx.fillStyle = "rgba(255,255,255,0.85)";
      ctx.fill();
    }
  }
}

function drawObstacle(ctx: Ctx, o: Obstacle, x: number, t: number) {
  ctx.save();
  ctx.translate(x, o.y);
  if (o.hit) ctx.globalAlpha = 0.5;
  // Rings on the water around it.
  const pulse = (t * 0.6 + o.at) % 1;
  ctx.beginPath();
  ctx.arc(0, 0, 15 + pulse * 6, 0, Math.PI * 2);
  ctx.strokeStyle = `rgba(255,255,255,${0.45 * (1 - pulse)})`;
  ctx.lineWidth = 1.5;
  ctx.stroke();
  ctx.rotate(Math.sin(t * 1.5 + o.at) * 0.15);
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
    outline(ctx, 1.5);
    // Grain and the sawn end.
    ctx.beginPath();
    ctx.moveTo(-9, -1.5);
    ctx.lineTo(4, -1.5);
    ctx.moveTo(-5, 1.8);
    ctx.lineTo(7, 1.8);
    ctx.strokeStyle = C.woodLight;
    ctx.lineWidth = 1.4;
    ctx.stroke();
    ctx.beginPath();
    ctx.ellipse(-11, 0, 2.4, 4, 0, 0, Math.PI * 2);
    ctx.fillStyle = C.woodLight;
    ctx.fill();
    outline(ctx, 1.2);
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
    // Folded wings.
    ctx.beginPath();
    ctx.moveTo(-4, -3);
    ctx.quadraticCurveTo(3, -5, 9, -1);
    ctx.moveTo(-4, 3);
    ctx.quadraticCurveTo(3, 5, 9, 1);
    ctx.strokeStyle = "#9fb4c4";
    ctx.lineWidth = 1.5;
    ctx.stroke();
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

/** Angular speed of the stroke; it rises with the boat speed. */
const strokeRate = (s: LaneState) => 5 + s.speed / 90;

/** Single scull from above: bow to the right, the rower faces the stern. */
function drawBoat(ctx: Ctx, s: LaneState) {
  const racing = s.out === null;
  const half = HULL.length / 2;
  ctx.save();
  ctx.translate(BOAT_X, s.y);
  ctx.rotate(heading(s));
  // Blink while no further warning can happen.
  if (racing && s.grace > 0 && Math.floor(s.grace * 8) % 2 === 1) ctx.globalAlpha = 0.55;

  // Wake: a V that opens and fades behind the stern.
  for (let k = 0; k < 3; k++) {
    ctx.strokeStyle = `rgba(255,255,255,${0.6 - k * 0.18})`;
    ctx.lineWidth = 2.2 - k * 0.4;
    ctx.beginPath();
    for (const side of [-1, 1]) {
      ctx.moveTo(-half - 3 - k * 11, side * (1.5 + k * 2.6));
      ctx.lineTo(-half - 11 - k * 11, side * (3.4 + k * 2.6));
    }
    ctx.stroke();
  }

  // Shadow on the water.
  ctx.beginPath();
  ctx.ellipse(0, 4, half * 0.92, 4.5, 0, 0, Math.PI * 2);
  ctx.fillStyle = "rgba(27,42,65,0.22)";
  ctx.fill();

  // Oars: from the catch (blades towards the bow) to the finish (towards the stern). The outer
  // oar of a turn sweeps wider, as it does when a sculler steers.
  const phase = racing ? Math.sin(s.t * strokeRate(s)) : 0;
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
  // Seams of the bow and stern decks, bow ball.
  ctx.beginPath();
  ctx.moveTo(16, 0);
  ctx.lineTo(half - 5, 0);
  ctx.moveTo(-22, 0);
  ctx.lineTo(-half + 5, 0);
  ctx.strokeStyle = C.cream;
  ctx.lineWidth = 1.5;
  ctx.stroke();
  disc(ctx, half, 0, 2, "#fff", 1);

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
  // Cap with its peak towards the stern.
  ctx.beginPath();
  ctx.ellipse(seat - 3.6, 0, 1.6, 2.6, 0, 0, Math.PI * 2);
  ctx.fillStyle = C.red;
  ctx.fill();
  disc(ctx, seat + 0.6, 0, 3, C.red, 1);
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
  const banks = [
    { from: 0, to: WORLD.top, edge: WORLD.top, inland: -1 },
    { from: WORLD.bottom, to: WORLD.height, edge: WORLD.bottom, inland: 1 },
  ];
  for (const b of banks) {
    ctx.fillStyle = C.leaf;
    ctx.fillRect(0, b.from, WORLD.width, b.to - b.from);
    // Sandy waterline.
    ctx.fillStyle = C.sand;
    ctx.fillRect(0, b.inland < 0 ? b.edge - 4 : b.edge, WORLD.width, 4);
    ctx.beginPath();
    ctx.moveTo(0, b.edge);
    ctx.lineTo(WORLD.width, b.edge);
    outline(ctx);
  }
  // Bushes and reeds, with the banks scrolling at the speed of the course.
  const span = 210;
  for (let x = -(dist % span) - 20; x < WORLD.width + 40; x += span) {
    bush(ctx, x + 20, 13, 11);
    bush(ctx, x + 112, 9, 8);
    reeds(ctx, x + 70, WORLD.top + 1);
    reeds(ctx, x + 172, WORLD.top + 1);
    bush(ctx, x + 146, WORLD.height + 3, 8);
    reeds(ctx, x + 40, WORLD.height);
  }
}

/** Three round crowns with one outline around them and a light spot on top. */
function bush(ctx: Ctx, x: number, y: number, r: number) {
  const crowns = [
    [x - r * 0.8, y + r * 0.25, r * 0.75],
    [x + r * 0.85, y + r * 0.3, r * 0.7],
    [x, y, r],
  ];
  for (const grow of [1.6, 0]) {
    ctx.fillStyle = grow > 0 ? C.ink : C.leafDark;
    for (const [cx, cy, cr] of crowns) {
      ctx.beginPath();
      ctx.arc(cx, cy, cr + grow, 0, Math.PI * 2);
      ctx.fill();
    }
  }
  ctx.beginPath();
  ctx.arc(x - r * 0.25, y - r * 0.25, r * 0.45, 0, Math.PI * 2);
  ctx.fillStyle = C.leafLight;
  ctx.fill();
}

function reeds(ctx: Ctx, x: number, y: number) {
  ctx.beginPath();
  for (const [dx, h] of [
    [-5, 9],
    [0, 13],
    [5, 10],
  ]) {
    ctx.moveTo(x + dx * 0.5, y);
    ctx.lineTo(x + dx, y - h);
  }
  outline(ctx, 1.5);
  ctx.beginPath();
  ctx.moveTo(x, y - 13);
  ctx.lineTo(x, y - 9);
  ctx.strokeStyle = C.wood;
  ctx.lineWidth = 3.5;
  ctx.stroke();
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
