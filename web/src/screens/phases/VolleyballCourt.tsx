import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import {
  ballPosition,
  BALL_RADIUS,
  COURT,
  FRAME,
  HIT,
  idealHitTime,
  initialRally,
  landingHint,
  NET,
  PAUSE,
  RECEIVER_RANGE,
  serve,
  SETTER,
  skills,
  step,
  swing,
  type Outcome,
  type RallyState,
} from "@/lib/volleyball";
import { t } from "@/i18n";

const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Slower game time with reduced motion. */
const CALM_SPEED = 0.6;

export interface CourtPlayer {
  name: string;
  speed: number;
  technik: number;
  kraft: number;
}

/**
 * The court for one rally at a time. onRelease reports the result as soon as the rally is decided
 * (so it can be saved), onLanded after a short pause.
 */
export function VolleyballCourt({
  receiver,
  attacker,
  disabled,
  onRelease,
  onLanded,
}: {
  receiver: CourtPlayer;
  attacker: CourtPlayer;
  disabled: boolean;
  onRelease: (won: boolean, outcome: Outcome) => void;
  onLanded: (won: boolean) => void;
}) {
  const [calm] = useState(reducedMotion);
  const sk = skills(receiver, attacker, calm);
  const [rally, setRally] = useState<RallyState>(initialRally);
  const state = useRef(rally);
  const target = useRef<number | null>(null);
  const keys = useRef({ left: false, right: false });
  const callbacks = useRef({ onRelease, onLanded });
  useEffect(() => {
    callbacks.current = { onRelease, onLanded };
  });

  const update = (next: RallyState) => {
    state.current = next;
    setRally(next);
  };

  // Game loop: fixed FRAME steps while the ball is in play.
  const running = rally.stage !== "ready" && rally.stage !== "over";
  useEffect(() => {
    if (!running) return;
    let last = performance.now() / 1000;
    let acc = 0;
    let raf = requestAnimationFrame(function loop() {
      const now = performance.now() / 1000;
      acc += Math.min(0.1, now - last) * (calm ? CALM_SPEED : 1);
      last = now;
      let s = state.current;
      while (acc >= FRAME && s.stage !== "over") {
        const k = keys.current;
        let want = target.current;
        if (k.left !== k.right) want = k.left ? RECEIVER_RANGE.min : RECEIVER_RANGE.max;
        else if (k.left || k.right) want = null;
        s = step(s, FRAME, want, sk, Math.random);
        acc -= FRAME;
      }
      update(s);
      if (s.stage === "over") {
        callbacks.current.onRelease(s.won === true, s.outcome ?? "dropped");
        return;
      }
      raf = requestAnimationFrame(loop);
    });
    return () => cancelAnimationFrame(raf);
    // sk only changes with the rally's players, and a new rally remounts the court.
  }, [running, calm]);

  // After a decided rally: pause, then report.
  const over = rally.stage === "over";
  useEffect(() => {
    if (!over) return;
    const won = state.current.won === true;
    const id = window.setTimeout(() => callbacks.current.onLanded(won), PAUSE * 1000);
    return () => window.clearTimeout(id);
  }, [over]);

  const act = () => {
    if (disabled) return;
    const s = state.current;
    if (s.stage === "ready") update(serve(s, Math.random));
    else if (s.stage === "set") update(swing(s, sk, Math.random));
  };

  const toCourtX = (e: PointerEvent<SVGSVGElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    return ((e.clientX - box.left) * COURT.width) / box.width;
  };
  const onPointerDown = (e: PointerEvent<SVGSVGElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    target.current = toCourtX(e);
    act();
  };
  const onPointerMove = (e: PointerEvent<SVGSVGElement>) => {
    if (e.pointerType === "mouse" || e.buttons > 0) target.current = toCourtX(e);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      e.preventDefault();
      target.current = null;
      keys.current[e.key === "ArrowLeft" ? "left" : "right"] = true;
    } else if (e.key === " " || e.key === "Enter") {
      e.preventDefault();
      if (!e.repeat) act();
    }
  };
  const onKeyUp = (e: KeyboardEvent) => {
    if (e.key === "ArrowLeft") keys.current.left = false;
    if (e.key === "ArrowRight") keys.current.right = false;
  };

  const ball = ballPosition(rally);
  const hint = landingHint(rally);
  const inWindow =
    rally.stage === "set" &&
    rally.flight !== null &&
    Math.abs(rally.t - idealHitTime(rally.flight)) <= sk.window * (0.55 + 0.45 * rally.pass);
  const line = { stroke: "var(--ink)", strokeWidth: 2.5, strokeLinecap: "round" as const };
  const floor = COURT.floor;

  return (
    <div
      role="application"
      tabIndex={0}
      aria-label={t("volleyball.courtAria")}
      onKeyDown={onKeyDown}
      onKeyUp={onKeyUp}
      onBlur={() => (keys.current = { left: false, right: false })}
      className="relative overflow-hidden rounded-[16px] border-2 border-ink outline-none focus-visible:ring-4 focus-visible:ring-lake"
      data-testid="volleyball-court"
    >
      <svg
        viewBox={`0 0 ${COURT.width} ${COURT.height}`}
        className="block w-full cursor-pointer touch-none select-none"
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        aria-hidden
      >
        <rect width={COURT.width} height={floor} fill="var(--water)" />
        <rect y={floor} width={COURT.width} height={COURT.height - floor} fill="#e2b36f" />
        <path d={`M0 ${floor}H${COURT.width}`} {...line} />
        {/* Court lines */}
        <path d={`M12 ${floor + 6}H${COURT.width - 12}`} stroke="white" strokeWidth={2} />
        {/* Where the incoming ball comes down */}
        {hint !== null && <ellipse cx={hint} cy={floor + 6} rx={16} ry={4} fill="var(--ink)" opacity={0.25} />}
        {/* Hitting point: green while the swing would be clean */}
        {rally.stage === "set" && (
          <circle
            cx={HIT.x}
            cy={HIT.y}
            r={BALL_RADIUS + 7}
            fill={inWindow ? "var(--leaf)" : "none"}
            fillOpacity={0.35}
            stroke={inWindow ? "var(--leaf)" : "var(--ink)"}
            strokeWidth={2}
            strokeDasharray={inWindow ? undefined : "4 4"}
          />
        )}
        {/* Our team: receiver, setter, attacker */}
        <Figure x={rally.receiverX} color="var(--navy)" label={receiver.name} />
        <Figure x={SETTER.x - 4} color="var(--navy)" />
        <Figure x={HIT.x + 6} color="var(--navy)" label={attacker.name} lift={rally.jumping ? 46 : 0} />
        {/* Hosts */}
        <Figure x={rally.defenderX} color="var(--destructive)" />
        <Figure x={214} color="var(--destructive)" />
        {/* Net */}
        <path d={`M${NET.x} ${floor}V${NET.top - 6}`} {...line} strokeWidth={3} />
        <rect x={NET.x - 3} y={NET.top - 6} width={6} height={52} fill="white" stroke="var(--ink)" strokeWidth={1.5} />
        <Ball x={ball.x} y={ball.y} />
        {rally.stage === "ready" && (
          <text x={COURT.width / 2} y={40} textAnchor="middle" fontSize={15} fontWeight={800} fill="var(--ink)">
            {t("volleyball.tapToServe")}
          </text>
        )}
      </svg>
    </div>
  );
}

function Figure({ x, color, label, lift = 0 }: { x: number; color: string; label?: string; lift?: number }) {
  const y = COURT.floor - lift;
  return (
    <g transform={`translate(${x} ${y})`} stroke="var(--ink)" strokeWidth={1.5}>
      <rect x={-7} y={-40} width={14} height={28} rx={6} fill={color} />
      <path d="M-4 -12v12M4 -12v12" strokeWidth={3} strokeLinecap="round" />
      <circle cy={-48} r={7} fill="#f3d2b3" />
      {label && (
        <text y={-60} textAnchor="middle" fontSize={10} fontWeight={700} fill="var(--ink)" stroke="none">
          {label}
        </text>
      )}
    </g>
  );
}

function Ball({ x, y }: { x: number; y: number }) {
  const r = BALL_RADIUS;
  return (
    <g transform={`translate(${x} ${y})`} stroke="var(--ink)" strokeWidth={1.5}>
      <circle r={r} fill="white" />
      <path
        d={`M${-r} 0c4 -4 ${2 * r - 4} -4 ${2 * r} 0M0 ${-r}c-4 4 -4 ${2 * r - 4} 0 ${2 * r}`}
        fill="none"
        stroke="var(--stat-speed)"
      />
    </g>
  );
}
