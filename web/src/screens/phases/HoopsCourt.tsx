import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import type { AgeGroup } from "@/api/types.gen";
import {
  addAim,
  aimFromDrag,
  aimOffset,
  BALL_RADIUS,
  BOARD,
  clampAim,
  COURT,
  DEFAULT_AIM,
  difficulty,
  FRAME,
  maxPower,
  previewPath,
  RIM,
  simulateShot,
  SPOTS,
  swayingAim,
  type Aim,
  type Point,
  type Shot,
} from "@/lib/hoops";
import { t } from "@/i18n";

/** Pause after a throw so the result can be seen, in seconds. */
const PAUSE = 0.5;

const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const seconds = () => performance.now() / 1000;

/**
 * The court for one throw at a time. onRelease reports the result as soon as the ball is thrown
 * (so it can be saved), onLanded when the flight has been shown.
 */
export function HoopsCourt({
  age,
  kraft,
  technik,
  throwIndex,
  disabled,
  onRelease,
  onLanded,
}: {
  age: AgeGroup;
  kraft: number;
  technik: number;
  throwIndex: number;
  disabled: boolean;
  onRelease: (hit: boolean) => void;
  onLanded: (hit: boolean) => void;
}) {
  const d = difficulty(technik);
  const limit = maxPower(kraft);
  const spots = SPOTS[age];
  const spot = spots[throwIndex % spots.length];
  const [calm] = useState(reducedMotion);
  const [aim, setAim] = useState<Aim | null>(null);
  const [flight, setFlight] = useState<Shot | null>(null);
  const [frame, setFrame] = useState(0);
  const [now, setNow] = useState(seconds);
  const drag = useRef<{ id: number; x: number; y: number } | null>(null);
  const landed = useRef(onLanded);
  useEffect(() => {
    landed.current = onLanded;
  });

  // The aim sways while the player is aiming.
  const aiming = aim !== null && !flight;
  useEffect(() => {
    if (!aiming) return;
    let raf = requestAnimationFrame(function loop() {
      setNow(seconds());
      raf = requestAnimationFrame(loop);
    });
    return () => cancelAnimationFrame(raf);
  }, [aiming]);

  // Plays the flight; with reduced motion the whole path is shown at once.
  useEffect(() => {
    if (!flight) return;
    const start = seconds();
    const last = flight.path.length - 1;
    const duration = calm ? 2 * PAUSE : last * FRAME + PAUSE;
    let raf = requestAnimationFrame(function loop() {
      const elapsed = seconds() - start;
      if (elapsed >= duration) {
        setFlight(null);
        landed.current(flight.hit);
        return;
      }
      setFrame(calm ? last : Math.min(last, Math.floor(elapsed / FRAME)));
      raf = requestAnimationFrame(loop);
    });
    return () => cancelAnimationFrame(raf);
  }, [flight, calm]);

  // Exactly what the preview shows is thrown: both use the offset at `now`.
  const actual = aim && swayingAim(aim, aimOffset(d, now, calm), limit);
  const blocked = disabled || flight !== null;

  const release = () => {
    if (!actual || blocked) return;
    const shot = simulateShot(actual, spot, d);
    setAim(null);
    setFrame(0);
    setFlight(shot);
    onRelease(shot.hit);
  };

  const toCourt = (e: PointerEvent<SVGSVGElement>): Point => {
    const box = e.currentTarget.getBoundingClientRect();
    const scale = COURT.width / box.width;
    return { x: (e.clientX - box.left) * scale, y: (e.clientY - box.top) * scale };
  };

  const onPointerDown = (e: PointerEvent<SVGSVGElement>) => {
    if (blocked || drag.current || e.button !== 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { id: e.pointerId, ...toCourt(e) };
    setAim(null);
  };
  const onPointerMove = (e: PointerEvent<SVGSVGElement>) => {
    const from = drag.current;
    if (!from || from.id !== e.pointerId) return;
    const p = toCourt(e);
    setAim(aimFromDrag(p.x - from.x, p.y - from.y, limit));
  };
  const onPointerUp = (e: PointerEvent<SVGSVGElement>) => {
    if (drag.current?.id !== e.pointerId) return;
    drag.current = null;
    release(); // does nothing after a very short pull
  };
  const onPointerCancel = (e: PointerEvent<SVGSVGElement>) => {
    if (drag.current?.id !== e.pointerId) return;
    drag.current = null;
    setAim(null);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    const step: Record<string, Aim> = {
      ArrowUp: { angle: 0.02, power: 0 },
      ArrowDown: { angle: -0.02, power: 0 },
      ArrowRight: { angle: 0, power: 0.01 },
      ArrowLeft: { angle: 0, power: -0.01 },
    };
    if (e.key in step) {
      e.preventDefault();
      if (!blocked && !drag.current) setAim((a) => (a ? clampAim(addAim(a, step[e.key]), limit) : DEFAULT_AIM));
    } else if (e.key === " " || e.key === "Enter") {
      e.preventDefault();
      if (e.repeat || blocked || drag.current) return;
      if (aim) release();
      else setAim(DEFAULT_AIM);
    } else if (e.key === "Escape" && !drag.current) {
      setAim(null);
    }
  };

  const ball = flight ? flight.path[Math.min(frame, flight.path.length - 1)] : spot;
  const rimLeft = RIM.right - d.rimWidth;
  const line = { stroke: "var(--ink)", strokeWidth: 2.5, strokeLinecap: "round" as const };

  return (
    <div
      role="application"
      tabIndex={0}
      aria-label={t("hoops.courtAria")}
      onKeyDown={onKeyDown}
      className="overflow-hidden rounded-[16px] border-2 border-ink outline-none focus-visible:ring-4 focus-visible:ring-lake"
      data-testid="hoops-court"
    >
      <svg
        viewBox={`0 0 ${COURT.width} ${COURT.height}`}
        className="block w-full cursor-crosshair touch-none select-none"
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerCancel}
        aria-hidden
      >
        <rect width={COURT.width} height={COURT.floor} fill="var(--water)" />
        <rect y={COURT.floor} width={COURT.width} height={COURT.height - COURT.floor} fill="#e2b36f" />
        <path d={`M0 ${COURT.floor}H${COURT.width}`} {...line} />
        {/* Pole and board */}
        <path d={`M348 ${COURT.floor}V96H338`} fill="none" {...line} strokeWidth={5} />
        <rect x={BOARD.x} y={BOARD.top} width={6} height={BOARD.bottom - BOARD.top} rx={1.5} fill="white" {...line} />
        {/* Force gauge: the box ends at this rower's limit (Kraft). */}
        <text x={14} y={22} fontSize={12} fontWeight={700} fill="var(--ink)">
          {t("hoops.force")}
        </text>
        <rect x={14} y={29} width={120} height={9} rx={4.5} fill="var(--ink)" opacity={0.12} />
        <rect
          x={14}
          y={29}
          width={120 * limit}
          height={9}
          rx={4.5}
          fill="white"
          stroke="var(--ink)"
          strokeWidth={1.5}
        />
        {actual && <rect x={14} y={29} width={120 * actual.power} height={9} rx={4.5} fill="var(--stat-kraft)" />}
        {/* Standing spot */}
        <ellipse cx={spot.x} cy={COURT.floor + 10} rx={22} ry={5} fill="var(--ink)" opacity={0.2} />
        {actual &&
          previewPath(actual, spot, d).map((p, i) => (
            <circle key={i} cx={p.x} cy={p.y} r={3} fill="var(--lake-deep)" opacity={0.85} />
          ))}
        {flight && calm && (
          <polyline
            points={flight.path.map((p) => `${p.x},${p.y}`).join(" ")}
            fill="none"
            stroke="var(--lake-deep)"
            strokeWidth={2}
            strokeDasharray="4 5"
          />
        )}
        <Ball x={ball.x} y={ball.y} />
        {/* Net and rim in front of the ball */}
        <path
          d={`M${rimLeft} ${RIM.y}l7 30h${d.rimWidth - 14}l7 -30M${rimLeft + 3} ${RIM.y + 14}h${d.rimWidth - 6}M${rimLeft + d.rimWidth / 2} ${RIM.y}v30`}
          fill="none"
          stroke="white"
          strokeWidth={2}
        />
        <path d={`M${rimLeft} ${RIM.y}H${BOARD.x}`} {...line} stroke="var(--destructive)" strokeWidth={4} />
      </svg>
    </div>
  );
}

function Ball({ x, y }: Point) {
  const r = BALL_RADIUS;
  return (
    <g transform={`translate(${x} ${y})`} stroke="var(--ink)" strokeWidth={1.5} fill="none">
      <circle r={r} fill="var(--stat-speed)" />
      <path d={`M${-r} 0H${r}M0 ${-r}V${r}M-7 -7c4 4 4 10 0 14M7 -7c-4 4 -4 10 0 14`} />
    </g>
  );
}
