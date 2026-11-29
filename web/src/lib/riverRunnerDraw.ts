import { BOAT_X, CRASH_SECONDS, WORLD, type RunnerState } from "@/lib/riverRunner";
import { C, drawBridge, drawEight, drawObstacle, outline } from "@/lib/riverRunnerSprites";

const W = WORLD.water;

export interface HudText {
  distance: string;
  best: string;
}

/** Draws one frame. ctx must already be scaled to world units. */
export function drawRunner(ctx: CanvasRenderingContext2D, s: RunnerState, hud: HudText): void {
  ctx.lineJoin = "round";
  ctx.lineCap = "round";
  drawBackdrop(ctx, s.dist);
  if (s.eightX !== null) drawEight(ctx, s.eightX, s.t);
  for (const o of s.obstacles) if (o.kind !== "bridge") drawObstacle(ctx, o, s.t);
  drawSculler(ctx, s);
  // Bridges pass in front of the sculler.
  for (const o of s.obstacles) if (o.kind === "bridge") drawBridge(ctx, o);
  drawHud(ctx, hud);
}

function drawBackdrop(ctx: CanvasRenderingContext2D, dist: number) {
  const sky = ctx.createLinearGradient(0, 0, 0, W);
  sky.addColorStop(0, "#8cc6ec");
  sky.addColorStop(1, "#e4f2fa");
  ctx.fillStyle = sky;
  ctx.fillRect(0, 0, WORLD.width, W);

  // Clouds drift slowly (parallax 0.05).
  ctx.fillStyle = "rgba(255,255,255,0.9)";
  const cloudShift = (dist * 0.05) % 300;
  for (let i = -1; i < 3; i++) {
    const x = i * 300 - cloudShift + 60;
    for (const [cx, cy, rx, ry] of [
      [x, 34, 32, 8],
      [x + 20, 28, 18, 8],
      [x + 170, 56, 26, 7],
      [x + 184, 51, 14, 6],
    ] as const) {
      ctx.beginPath();
      ctx.ellipse(cx, cy, rx, ry, 0, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  // Far bank: a tree line with a boathouse now and then (parallax 0.3).
  const tile = 160;
  const shift = (dist * 0.3) % tile;
  ctx.beginPath();
  ctx.moveTo(0, W);
  for (let x = -shift; x < WORLD.width + tile; x += tile) {
    ctx.lineTo(x, W - 22);
    ctx.quadraticCurveTo(x + 18, W - 46, x + 38, W - 30);
    ctx.quadraticCurveTo(x + 56, W - 52, x + 80, W - 32);
    ctx.quadraticCurveTo(x + 96, W - 40, x + 112, W - 26);
    ctx.quadraticCurveTo(x + 136, W - 48, x + tile, W - 22);
  }
  ctx.lineTo(WORLD.width, W);
  ctx.closePath();
  ctx.fillStyle = C.leaf;
  ctx.fill();
  outline(ctx, 1.5);

  const houseTile = 640;
  const hx = 380 - ((dist * 0.3) % houseTile);
  for (const x of [hx, hx + houseTile]) {
    ctx.beginPath();
    ctx.rect(x, W - 24, 46, 24);
    ctx.fillStyle = C.cream;
    ctx.fill();
    outline(ctx, 1.5);
    ctx.beginPath();
    ctx.moveTo(x - 5, W - 24);
    ctx.lineTo(x + 23, W - 38);
    ctx.lineTo(x + 51, W - 24);
    ctx.closePath();
    ctx.fillStyle = C.red;
    ctx.fill();
    outline(ctx, 1.5);
    ctx.fillStyle = C.navy;
    ctx.fillRect(x + 8, W - 14, 30, 14);
  }

  const water = ctx.createLinearGradient(0, W, 0, WORLD.height);
  water.addColorStop(0, "#3f8fcf");
  water.addColorStop(1, "#1f5f99");
  ctx.fillStyle = water;
  ctx.fillRect(0, W - 4, WORLD.width, WORLD.height - W + 4);
  ctx.beginPath();
  ctx.moveTo(0, W - 4);
  ctx.lineTo(WORLD.width, W - 4);
  outline(ctx, 1.5);

  // Ripples move with the river.
  ctx.strokeStyle = "rgba(255,255,255,0.35)";
  ctx.lineWidth = 2;
  ctx.setLineDash([18, 14]);
  for (const [y, factor] of [
    [W + 14, 0.8],
    [W + 32, 1],
    [W + 50, 1.2],
  ] as const) {
    ctx.lineDashOffset = (dist * factor) % 32;
    ctx.beginPath();
    ctx.moveTo(0, y);
    ctx.lineTo(WORLD.width, y);
    ctx.stroke();
  }
  ctx.setLineDash([]);
}

function drawSculler(ctx: CanvasRenderingContext2D, s: RunnerState) {
  const y = W - s.lift;
  ctx.save();
  ctx.translate(BOAT_X, y);
  if (s.crash !== null) {
    // Capsize: roll over towards the viewer and sink a little.
    const k = Math.min(1, s.crash / CRASH_SECONDS);
    ctx.translate(0, k * 10);
    ctx.rotate(-k * 1.9);
  }
  // Stroke cycle: the oar sweeps between catch and finish; faster with the river speed.
  const phase = s.crash === null && !s.ducking ? Math.sin(s.t * (6 + s.speed / 80)) : 0;
  const lean = s.ducking ? 1 : 0;

  // Hull: long and slim, bow to the right.
  ctx.beginPath();
  ctx.moveTo(-46, -5);
  ctx.quadraticCurveTo(0, -8, 52, -5);
  ctx.quadraticCurveTo(10, 3, -40, 1);
  ctx.closePath();
  ctx.fillStyle = C.sun;
  ctx.fill();
  outline(ctx);

  // Body: the rower faces the stern (left); lying back means leaning towards the bow.
  const hip = { x: -2, y: -7 };
  const shoulder = lean ? { x: 20, y: -15 } : { x: -2 + phase * 6, y: -32 };
  const head = lean ? { x: 27, y: -17 } : { x: shoulder.x - 2 + phase * 2, y: -39 };
  ctx.beginPath();
  ctx.moveTo(hip.x, hip.y);
  ctx.lineTo(-14, -14 + lean * 6);
  ctx.lineTo(-22, -6);
  outline(ctx, 3);
  ctx.beginPath();
  ctx.moveTo(hip.x, hip.y);
  ctx.lineTo(shoulder.x, shoulder.y);
  ctx.strokeStyle = C.navy;
  ctx.lineWidth = 7;
  ctx.stroke();
  ctx.beginPath();
  ctx.arc(head.x, head.y, 5, 0, Math.PI * 2);
  ctx.fillStyle = C.skin;
  ctx.fill();
  outline(ctx, 1.5);
  ctx.beginPath();
  ctx.arc(head.x, head.y - 1, 5, Math.PI, Math.PI * 2);
  ctx.fillStyle = C.red;
  ctx.fill();

  // Oar: handle at the hands, blade in the water behind (catch) or ahead (finish).
  const hands = lean ? { x: 14, y: -12 } : { x: shoulder.x - 8 - phase * 4, y: shoulder.y + 10 };
  const blade = lean ? { x: 40, y: 2 } : { x: -2 - phase * 26, y: s.lift > 0 ? 4 : 6 };
  ctx.beginPath();
  ctx.moveTo(hands.x, hands.y);
  ctx.lineTo(blade.x, blade.y);
  outline(ctx, 2.5);
  ctx.beginPath();
  ctx.ellipse(blade.x, blade.y, 7, 3, Math.atan2(blade.y - hands.y, blade.x - hands.x), 0, Math.PI * 2);
  ctx.fillStyle = C.lake;
  ctx.fill();
  outline(ctx, 1.5);
  ctx.restore();

  // Splash under the boat after a hop.
  if (s.lift > 0) {
    ctx.beginPath();
    ctx.ellipse(BOAT_X, W, 28 - Math.min(20, s.lift / 3), 2.5, 0, 0, Math.PI * 2);
    ctx.fillStyle = "rgba(255,255,255,0.5)";
    ctx.fill();
  }
}

function drawHud(ctx: CanvasRenderingContext2D, hud: HudText) {
  ctx.textAlign = "right";
  ctx.textBaseline = "top";
  ctx.fillStyle = C.ink;
  ctx.font = "italic 800 32px 'Barlow Condensed', 'Arial Narrow', sans-serif";
  ctx.fillText(hud.distance, WORLD.width - 12, 8);
  ctx.font = "700 19px 'Barlow Condensed', 'Arial Narrow', sans-serif";
  ctx.fillStyle = C.navy;
  ctx.fillText(hud.best, WORLD.width - 12, 42);
}
