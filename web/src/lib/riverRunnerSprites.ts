import { BRIDGE_GAP, WORLD, type Obstacle } from "@/lib/riverRunner";

/** Obstacle and background-boat sprites of the river runner, drawn in world units. */

/** Palette from index.css (canvas cannot read CSS variables cheaply every frame). */
export const C = {
  ink: "#1b2a41",
  navy: "#1f3a5f",
  lake: "#2b78bb",
  cream: "#fdf6e3",
  sun: "#f3c431",
  red: "#c2412d",
  leaf: "#5f9a41",
  leafDark: "#4f8f32",
  stone: "#d9c7a6",
  wood: "#8a5a33",
  skin: "#f2c9a0",
};
const W = WORLD.water;

export function outline(ctx: CanvasRenderingContext2D, width = 2) {
  ctx.strokeStyle = C.ink;
  ctx.lineWidth = width;
  ctx.stroke();
}

/** The eight in the far lane, rowing upstream (to the left), small because it is farther away. */
export function drawEight(ctx: CanvasRenderingContext2D, x: number, t: number) {
  const y = W - 2;
  ctx.beginPath();
  ctx.moveTo(x - 70, y - 3);
  ctx.lineTo(x + 70, y - 3);
  ctx.lineTo(x + 64, y + 1);
  ctx.lineTo(x - 64, y + 1);
  ctx.closePath();
  ctx.fillStyle = C.red;
  ctx.fill();
  outline(ctx, 1.2);
  const swing = Math.sin(t * 9) * 3;
  for (let i = 0; i < 8; i++) {
    const rx = x - 52 + i * 14;
    ctx.beginPath();
    ctx.moveTo(rx, y - 3);
    ctx.lineTo(rx + swing * 0.6, y - 11);
    outline(ctx, 2);
    ctx.beginPath();
    ctx.arc(rx + swing * 0.6, y - 13, 2, 0, Math.PI * 2);
    ctx.fillStyle = C.skin;
    ctx.fill();
  }
}

export function drawObstacle(ctx: CanvasRenderingContext2D, o: Obstacle, t: number) {
  const bob = Math.sin(t * 3 + o.x * 0.05) * 1.2;
  ctx.save();
  ctx.translate(o.x, W + bob);
  switch (o.kind) {
    case "buoy":
      ctx.beginPath();
      ctx.moveTo(2, 0);
      ctx.lineTo(9, -o.h);
      ctx.lineTo(16, 0);
      ctx.closePath();
      ctx.fillStyle = C.red;
      ctx.fill();
      ctx.fillStyle = "#fff";
      ctx.fillRect(5, -12, 8, 4);
      ctx.beginPath();
      ctx.moveTo(2, 0);
      ctx.lineTo(9, -o.h);
      ctx.lineTo(16, 0);
      ctx.closePath();
      outline(ctx);
      break;
    case "driftwood":
      ctx.beginPath();
      ctx.roundRect(0, -o.h, o.w, o.h + 2, 5);
      ctx.fillStyle = C.wood;
      ctx.fill();
      outline(ctx);
      ctx.beginPath();
      ctx.moveTo(40, -o.h);
      ctx.lineTo(48, -o.h - 7);
      ctx.moveTo(14, -4);
      ctx.lineTo(24, -4);
      outline(ctx, 1.5);
      break;
    case "swan": {
      ctx.beginPath();
      ctx.ellipse(20, -8, 16, 8, 0, Math.PI, Math.PI * 2);
      ctx.quadraticCurveTo(36, 2, 20, 2);
      ctx.quadraticCurveTo(4, 2, 4, -8);
      ctx.fillStyle = "#fff";
      ctx.fill();
      outline(ctx);
      // Neck and head face the sculler (left).
      ctx.beginPath();
      ctx.moveTo(10, -12);
      ctx.quadraticCurveTo(2, -20, 8, -26);
      ctx.quadraticCurveTo(12, -30, 8, -30);
      ctx.strokeStyle = C.ink;
      ctx.lineWidth = 6;
      ctx.stroke();
      ctx.strokeStyle = "#fff";
      ctx.lineWidth = 3;
      ctx.stroke();
      ctx.beginPath();
      ctx.moveTo(6, -30);
      ctx.lineTo(0, -28);
      ctx.lineTo(6, -27);
      ctx.fillStyle = "#f5a524";
      ctx.fill();
      outline(ctx, 1.2);
      break;
    }
    case "motorboat":
      ctx.beginPath();
      ctx.rect(14, -o.h, 26, 12);
      ctx.fillStyle = C.navy;
      ctx.fill();
      outline(ctx);
      ctx.fillStyle = "#acd5f3";
      ctx.fillRect(18, -o.h + 3, 8, 6);
      ctx.fillRect(29, -o.h + 3, 8, 6);
      ctx.beginPath();
      ctx.moveTo(0, -12);
      ctx.lineTo(o.w, -12);
      ctx.lineTo(o.w - 8, 2);
      ctx.lineTo(4, 2);
      ctx.closePath();
      ctx.fillStyle = "#fff";
      ctx.fill();
      outline(ctx);
      ctx.fillStyle = C.lake;
      ctx.fillRect(4, -7, o.w - 12, 2);
      // Mooring line to a small buoy behind it.
      ctx.beginPath();
      ctx.moveTo(o.w - 6, -10);
      ctx.quadraticCurveTo(o.w + 8, -2, o.w + 16, -2);
      outline(ctx, 1.2);
      ctx.beginPath();
      ctx.arc(o.w + 18, -2, 3, 0, Math.PI * 2);
      ctx.fillStyle = C.sun;
      ctx.fill();
      outline(ctx, 1.2);
      break;
    case "wake":
      ctx.beginPath();
      ctx.moveTo(-6, 2);
      ctx.quadraticCurveTo(6, -o.h - 2, 16, -o.h);
      ctx.quadraticCurveTo(28, -o.h + 2, o.w + 6, 2);
      ctx.closePath();
      ctx.fillStyle = C.lake;
      ctx.fill();
      outline(ctx);
      ctx.beginPath();
      ctx.moveTo(4, -o.h + 4);
      ctx.quadraticCurveTo(12, -o.h - 3, 22, -o.h + 1);
      ctx.strokeStyle = "#fff";
      ctx.lineWidth = 3;
      ctx.stroke();
      break;
    case "bridge":
      break;
  }
  ctx.restore();
}

/** A footbridge crossing the river, seen along its deck: a low stone beam with a railing. */
export function drawBridge(ctx: CanvasRenderingContext2D, o: Obstacle) {
  const bottom = W - BRIDGE_GAP;
  ctx.fillStyle = "rgba(27,42,65,0.18)";
  ctx.fillRect(o.x + 4, W - 2, o.w, 6);
  ctx.beginPath();
  ctx.rect(o.x, bottom - 22, o.w, 22);
  ctx.fillStyle = C.stone;
  ctx.fill();
  outline(ctx);
  ctx.beginPath();
  ctx.moveTo(o.x, bottom - 6);
  ctx.lineTo(o.x + o.w, bottom - 6);
  outline(ctx, 1.2);
  // Railing.
  ctx.beginPath();
  ctx.moveTo(o.x, bottom - 44);
  ctx.lineTo(o.x + o.w, bottom - 44);
  for (let x = o.x + 4; x <= o.x + o.w - 2; x += 11) {
    ctx.moveTo(x, bottom - 44);
    ctx.lineTo(x, bottom - 22);
  }
  outline(ctx, 2.5);
}
