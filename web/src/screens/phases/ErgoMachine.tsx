import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { catchZone, formatSplit, inZone, pointerAt, splitSeconds, strokeMeters, strokeRate } from "@/lib/ergo";
import { t } from "@/i18n";

/** Pause after a stroke so the result can be seen, in seconds. */
const PAUSE = 0.7;
/** Duration of the pull animation after the player pulled, in seconds. */
const DRIVE = 0.3;

const seconds = () => performance.now() / 1000;
const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const W = 360;
const H = 210;
const FLOOR = 190;
const BAR = { x: 190, y: 26, width: 154, height: 14 };
const FEET = { x: 118, y: 160 };
const SEAT = { catch: 150, finish: 236, y: 158 };
const THIGH = 60;
const TORSO = 58;
const FLYWHEEL = { x: 62, y: 148, r: 26 };

/**
 * The ergometer for one stroke at a time. The pointer sweeps over the timing bar and the rower
 * slides with it; pulling while the pointer is in the green zone is a clean stroke. onRelease
 * reports the result at once (so it can be saved), onLanded when the stroke has been shown.
 * `strokes` are this rower's results so far (for the monitor).
 */
export function ErgoMachine({
  kraft,
  strokes,
  disabled,
  onRelease,
  onLanded,
}: {
  kraft: number;
  strokes: boolean[];
  disabled: boolean;
  onRelease: (clean: boolean) => void;
  onLanded: (clean: boolean) => void;
}) {
  const stroke = strokes.length;
  const zone = catchZone(kraft, stroke);
  const [calm] = useState(reducedMotion);
  const [now, setNow] = useState(seconds);
  const [pulled, setPulled] = useState<{ clean: boolean; at: number; from: number } | null>(null);
  const start = useRef(seconds());
  const box = useRef<HTMLDivElement>(null);
  const landed = useRef(onLanded);
  useEffect(() => {
    landed.current = onLanded;
  });

  useEffect(() => box.current?.focus({ preventScroll: true }), []);

  // One animation loop drives the pointer, the rower and the end of a pulled stroke.
  useEffect(() => {
    let raf = requestAnimationFrame(function loop() {
      setNow(seconds());
      raf = requestAnimationFrame(loop);
    });
    return () => cancelAnimationFrame(raf);
  }, []);

  useEffect(() => {
    if (!pulled) return;
    const id = window.setTimeout(() => {
      setPulled(null);
      start.current = seconds();
      landed.current(pulled.clean);
    }, PAUSE * 1000);
    return () => window.clearTimeout(id);
  }, [pulled]);

  const blocked = disabled || pulled !== null;
  const pointer = pulled ? { pos: pulled.from, drive: true } : pointerAt(now - start.current, stroke);
  const pose = pulled ? pulled.from + (1 - pulled.from) * Math.min(1, (now - pulled.at) / DRIVE) : pointer.pos;

  const pull = () => {
    if (blocked) return;
    const { pos } = pointerAt(seconds() - start.current, stroke);
    const clean = inZone(pos, zone);
    setPulled({ clean, at: seconds(), from: pos });
    onRelease(clean);
  };

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    box.current?.focus({ preventScroll: true });
    pull();
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== " " && e.key !== "Enter") return;
    e.preventDefault();
    if (!e.repeat) pull();
  };

  const meters = strokes.reduce((m, clean) => m + strokeMeters(clean, kraft), 0);
  const last = strokes.at(-1);
  const zoneFill = pulled ? (pulled.clean ? "var(--leaf)" : "var(--destructive)") : "var(--stat-kraft)";
  const spin = calm ? 0 : (now * (pulled ? 900 : 140)) % 360;

  return (
    <div
      ref={box}
      role="application"
      tabIndex={0}
      aria-label={t("ergo.machineAria")}
      onKeyDown={onKeyDown}
      onPointerDown={onPointerDown}
      className="cursor-pointer touch-none overflow-hidden rounded-[16px] border-2 border-ink outline-none select-none focus-visible:ring-4 focus-visible:ring-lake"
      data-testid="ergo-machine"
    >
      <svg viewBox={`0 0 ${W} ${H}`} className="block w-full" aria-hidden>
        {/* Gym hall in winter */}
        <rect width={W} height={FLOOR} fill="var(--water-2)" />
        <rect y={FLOOR} width={W} height={H - FLOOR} fill="#e2b36f" />
        <path d={`M0 ${FLOOR}H${W}`} stroke="var(--ink)" strokeWidth={2.5} />
        <Snowflake x={140} y={20} />
        <Snowflake x={326} y={84} />

        {/* Timing bar */}
        <text x={BAR.x} y={BAR.y - 6} fontSize={12} fontWeight={700} fill="var(--ink)">
          {t("ergo.timing")}
        </text>
        <rect {...BAR} rx={7} fill="white" stroke="var(--ink)" strokeWidth={1.5} />
        <rect
          x={BAR.x + BAR.width * zone.from}
          y={BAR.y}
          width={BAR.width * (zone.to - zone.from)}
          height={BAR.height}
          fill={zoneFill}
          stroke="var(--ink)"
          strokeWidth={1.5}
        />
        <path
          d={`M${BAR.x + BAR.width * pointer.pos} ${BAR.y - 3}v${BAR.height + 6}`}
          stroke="var(--ink)"
          strokeWidth={3.5}
          strokeLinecap="round"
        />

        <Ergometer spin={spin} />
        <Monitor
          split={last === undefined ? "–:––" : formatSplit(splitSeconds(last, kraft))}
          meters={meters}
          rate={strokeRate(stroke)}
        />
        <Rower pose={pose} />
      </svg>
    </div>
  );
}

function Snowflake({ x, y }: { x: number; y: number }) {
  return (
    <path
      transform={`translate(${x} ${y})`}
      d="M0 -7V7M-6 -3.5L6 3.5M-6 3.5L6 -3.5"
      stroke="white"
      strokeWidth={2}
      strokeLinecap="round"
    />
  );
}

function Ergometer({ spin }: { spin: number }) {
  const line = { stroke: "var(--ink)", strokeWidth: 2.5, strokeLinecap: "round" as const, fill: "none" };
  return (
    <g>
      {/* Rail and legs */}
      <path d={`M70 172H330M86 172V${FLOOR}M320 172V${FLOOR}`} {...line} strokeWidth={4} />
      {/* Footplate */}
      <path d={`M${FEET.x - 6} 174L${FEET.x + 2} 152`} {...line} strokeWidth={5} />
      {/* Flywheel housing with fan */}
      <circle cx={FLYWHEEL.x} cy={FLYWHEEL.y} r={FLYWHEEL.r} fill="var(--lake)" stroke="var(--ink)" strokeWidth={2.5} />
      <g transform={`translate(${FLYWHEEL.x} ${FLYWHEEL.y}) rotate(${spin})`}>
        <path d="M-18 0H18M0 -18V18M-13 -13L13 13M-13 13L13 -13" stroke="white" strokeWidth={2} opacity={0.8} />
      </g>
      <circle cx={FLYWHEEL.x} cy={FLYWHEEL.y} r={5} fill="var(--ink)" />
      <path d={`M${FLYWHEEL.x + 4} ${FLYWHEEL.y + FLYWHEEL.r - 2}L86 172`} {...line} strokeWidth={4} />
      {/* Monitor arm */}
      <path d={`M${FLYWHEEL.x + 4} ${FLYWHEEL.y - FLYWHEEL.r + 1}L58 88`} {...line} strokeWidth={3} />
    </g>
  );
}

function Monitor({ split, meters, rate }: { split: string; meters: number; rate: number }) {
  return (
    <g transform="translate(12 38)">
      <rect width={88} height={50} rx={6} fill="#22343c" stroke="var(--ink)" strokeWidth={2} />
      <text x={7} y={22} fontSize={16} fontWeight={800} fill="#b9f27c" fontFamily="ui-monospace, monospace">
        {split}
      </text>
      <text x={80} y={22} fontSize={8} fill="#b9f27c" textAnchor="end">
        {t("ergo.split")}
      </text>
      <text x={8} y={40} fontSize={10} fontWeight={700} fill="#b9f27c" fontFamily="ui-monospace, monospace">
        {meters} m
      </text>
      <text x={80} y={40} fontSize={9} fill="#b9f27c" textAnchor="end">
        {rate} {t("ergo.spm")}
      </text>
    </g>
  );
}

/** Stick-figure rower: pose 0 = catch (knees up, leaning forward), 1 = finish (legs down, leaning back). */
function Rower({ pose }: { pose: number }) {
  const hip = { x: SEAT.catch + (SEAT.finish - SEAT.catch) * pose, y: SEAT.y };
  const dx = FEET.x - hip.x;
  const dy = FEET.y - hip.y;
  const d = Math.hypot(dx, dy);
  const lift = Math.sqrt(Math.max(0, THIGH * THIGH - (d / 2) ** 2));
  const knee = { x: (hip.x + FEET.x) / 2, y: (hip.y + FEET.y) / 2 - lift };
  const lean = ((-25 + 45 * pose) * Math.PI) / 180;
  const shoulder = { x: hip.x + TORSO * Math.sin(lean), y: hip.y - TORSO * Math.cos(lean) };
  const head = { x: shoulder.x + 14 * Math.sin(lean), y: shoulder.y - 14 * Math.cos(lean) };
  const handle = {
    x: shoulder.x - 40 + 26 * pose,
    y: shoulder.y + 18 + 4 * pose,
  };
  const elbow = {
    x: (shoulder.x + handle.x) / 2 + 10 * pose,
    y: (shoulder.y + handle.y) / 2 + 8 * pose,
  };
  const limb = {
    stroke: "var(--ink)",
    strokeWidth: 6,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    fill: "none",
  };
  return (
    <g>
      {/* Chain from the flywheel to the handle */}
      <path
        d={`M${FLYWHEEL.x + 6} ${FLYWHEEL.y - 6}L${handle.x} ${handle.y}`}
        stroke="var(--ink)"
        strokeWidth={1.5}
        strokeDasharray="3 2"
      />
      {/* Seat */}
      <rect
        x={hip.x - 14}
        y={SEAT.y + 6}
        width={28}
        height={7}
        rx={3}
        fill="var(--destructive)"
        stroke="var(--ink)"
        strokeWidth={2}
      />
      <path d={`M${hip.x} ${hip.y}L${knee.x} ${knee.y}L${FEET.x} ${FEET.y}`} {...limb} stroke="var(--navy)" />
      <path d={`M${hip.x} ${hip.y}L${shoulder.x} ${shoulder.y}`} {...limb} strokeWidth={9} stroke="var(--lake-deep)" />
      <path
        d={`M${shoulder.x} ${shoulder.y}L${elbow.x} ${elbow.y}L${handle.x} ${handle.y}`}
        {...limb}
        strokeWidth={5}
      />
      <rect x={handle.x - 3} y={handle.y - 7} width={6} height={14} rx={2} fill="var(--ink)" />
      <circle cx={head.x} cy={head.y} r={9} fill="#f2c9a0" stroke="var(--ink)" strokeWidth={2} />
      {/* Winter beanie */}
      <path
        d={`M${head.x - 9} ${head.y - 1}a9 9 0 0 1 18 0z`}
        fill="var(--destructive)"
        stroke="var(--ink)"
        strokeWidth={1.5}
      />
    </g>
  );
}
