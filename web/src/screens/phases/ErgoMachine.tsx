import { useEffect, useId, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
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
const SKIN = "#f2c9a0";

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
      {/* No CSS transitions: the reduced-motion rule in index.css gives every element one, and moving
          parts would lag behind the frame. */}
      <svg viewBox={`0 0 ${W} ${H}`} className="block w-full **:transition-none" aria-hidden>
        <Gym now={calm ? 0 : now} />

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
          stroke="white"
          strokeWidth={6.5}
          strokeLinecap="round"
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

const WINDOW = { x: 112, y: 52, width: 232, height: 62 };

/** The boathouse gym in winter: a window band with the snowy lake, wall panelling and floorboards. */
function Gym({ now }: { now: number }) {
  const clip = useId();
  const { x, y, width, height } = WINDOW;
  const pane = width / 4;
  return (
    <g>
      <rect width={W} height={FLOOR} fill="var(--water-2)" />
      <rect y={134} width={W} height={FLOOR - 134} fill="#bcd6e6" />
      <path d={`M0 134H${W}`} stroke="var(--ink)" strokeOpacity={0.3} strokeWidth={2} />

      <clipPath id={clip}>
        <rect {...WINDOW} rx={5} />
      </clipPath>
      <g clipPath={`url(#${clip})`}>
        <rect {...WINDOW} fill="#eaf4fa" />
        {/* Far shore with snow-covered trees, then the frozen lake */}
        <path
          d="M108 96C116 82 126 82 132 90C140 76 154 78 160 90C170 82 180 84 186 92C198 80 210 80 216 91C226 78 242 80 248 91C258 84 268 84 274 92C284 78 298 78 304 90C314 80 328 82 334 91L350 86V100H108Z"
          fill="#a9c8d8"
        />
        <rect x={x} y={97} width={width} height={20} fill="#cfe4f0" />
        <path d="M124 104h28M196 108h34M284 103h30" stroke="white" strokeWidth={2} strokeLinecap="round" />
        {Array.from({ length: 18 }, (_, i) => (
          <circle
            key={i}
            cx={x + ((i * 53 + 11 + Math.sin(now * 0.8 + i) * 4) % width)}
            cy={y + ((i * 29 + now * (7 + (i % 3) * 3)) % (height + 4)) - 2}
            r={i % 3 === 0 ? 1.9 : 1.3}
            fill="white"
          />
        ))}
      </g>
      {/* Frame, mullions and sill */}
      <path d={[1, 2, 3].map((k) => `M${x + pane * k} ${y}v${height}`).join("")} stroke="white" strokeWidth={4} />
      <rect {...WINDOW} rx={5} fill="none" stroke="var(--ink)" strokeOpacity={0.55} strokeWidth={2} />
      <rect
        x={x - 5}
        y={y + height}
        width={width + 10}
        height={5}
        rx={2}
        fill="white"
        stroke="var(--ink)"
        strokeOpacity={0.55}
        strokeWidth={1.5}
      />

      <rect y={FLOOR} width={W} height={H - FLOOR} fill="#e2b36f" />
      <path
        d={`M0 ${FLOOR + 10}H${W}M52 ${FLOOR}v10M164 ${FLOOR}v10M276 ${FLOOR}v10M108 ${FLOOR + 10}v10M220 ${FLOOR + 10}v10M332 ${FLOOR + 10}v10`}
        stroke="#b98645"
        strokeWidth={1.5}
      />
      <ellipse cx={196} cy={FLOOR + 5} rx={142} ry={4} fill="var(--ink)" opacity={0.16} />
      <path d={`M0 ${FLOOR}H${W}`} stroke="var(--ink)" strokeWidth={2.5} />
    </g>
  );
}

/** A line with the ink outline of the card art. */
function Outlined({ d, width, color }: { d: string; width: number; color: string }) {
  const line = { d, fill: "none", strokeLinecap: "round" as const, strokeLinejoin: "round" as const };
  return (
    <>
      <path {...line} stroke="var(--ink)" strokeWidth={width + 3.5} />
      <path {...line} stroke={color} strokeWidth={width} />
    </>
  );
}

function Ergometer({ spin }: { spin: number }) {
  const { x, y, r } = FLYWHEEL;
  return (
    <g>
      {/* Legs with feet, then the rail */}
      <Outlined
        d={`M88 174V${FLOOR - 3}M80 ${FLOOR - 3}H96M318 174V${FLOOR - 3}M310 ${FLOOR - 3}H326`}
        width={2.5}
        color="#7c8a99"
      />
      <Outlined d="M74 172H328" width={4} color="var(--silver)" />
      {/* Monitor arm */}
      <Outlined d={`M${x + 2} ${y - r + 2}L56 90`} width={2.5} color="#7c8a99" />
      {/* Flywheel: housing, turning fan, protective grille */}
      <circle cx={x} cy={y} r={r} fill="var(--lake-deep)" stroke="var(--ink)" strokeWidth={2.5} />
      <circle cx={x} cy={y} r={r - 5} fill="var(--lake)" />
      <g transform={`translate(${x} ${y}) rotate(${spin})`}>
        {Array.from({ length: 8 }, (_, i) => (
          <path
            key={i}
            transform={`rotate(${i * 45})`}
            d="M0 -5Q6 -11 3 -19L-3 -19Q0 -11 -3 -5Z"
            fill="white"
            opacity={0.75}
          />
        ))}
      </g>
      <g fill="none" stroke="var(--ink)" strokeOpacity={0.35}>
        <circle cx={x} cy={y} r={r - 5} />
        <circle cx={x} cy={y} r={r - 12} />
      </g>
      <circle cx={x} cy={y} r={5} fill="var(--sun)" stroke="var(--ink)" strokeWidth={2} />
      {/* Footplate */}
      <Outlined d={`M${FEET.x - 9} 173L${FEET.x} 150`} width={3.5} color="var(--silver)" />
    </g>
  );
}

function Monitor({ split, meters, rate }: { split: string; meters: number; rate: number }) {
  return (
    <g transform="translate(12 38)">
      <rect width={88} height={50} rx={7} fill="#44566a" stroke="var(--ink)" strokeWidth={2} />
      <rect x={4} y={4} width={80} height={42} rx={4} fill="#22343c" />
      <path d="M8 28H80" stroke="#b9f27c" strokeOpacity={0.25} />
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

/** The rower: pose 0 = catch (knees up, leaning forward), 1 = finish (legs down, leaning back). */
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
  // Direction from the hips to the shoulders, for the stripe on the shirt.
  const along = (k: number) => `${hip.x + (shoulder.x - hip.x) * k} ${hip.y + (shoulder.y - hip.y) * k}`;
  return (
    <g>
      {/* Chain from the flywheel to the handle */}
      <path
        d={`M${FLYWHEEL.x + 6} ${FLYWHEEL.y - 6}L${handle.x} ${handle.y}`}
        stroke="var(--ink)"
        strokeWidth={1.5}
        strokeDasharray="3 2"
      />
      {/* Seat on its rollers */}
      <g fill="var(--ink)">
        <circle cx={hip.x - 8} cy={SEAT.y + 13} r={2.5} />
        <circle cx={hip.x + 8} cy={SEAT.y + 13} r={2.5} />
      </g>
      <rect
        x={hip.x - 14}
        y={SEAT.y + 6}
        width={28}
        height={6}
        rx={3}
        fill="var(--destructive)"
        stroke="var(--ink)"
        strokeWidth={2}
      />
      {/* Leg with shoe */}
      <Outlined d={`M${hip.x} ${hip.y}L${knee.x} ${knee.y}L${FEET.x + 3} ${FEET.y}`} width={8} color="var(--navy)" />
      <Outlined d={`M${FEET.x + 3} ${FEET.y + 3}L${FEET.x + 1} ${FEET.y - 6}`} width={5} color="white" />
      {/* Neck, then the shirt with a chest stripe */}
      <Outlined d={`M${shoulder.x} ${shoulder.y}L${head.x} ${head.y}`} width={5} color={SKIN} />
      <Outlined d={`M${hip.x} ${hip.y}L${shoulder.x} ${shoulder.y}`} width={13} color="var(--lake)" />
      <path d={`M${along(0.62)}L${along(0.72)}`} stroke="white" strokeWidth={13} />
      <Head x={head.x} y={head.y} tilt={-8 + 16 * pose} />
      {/* Arm with a short sleeve, holding the handle */}
      <Outlined
        d={`M${shoulder.x} ${shoulder.y + 3}L${elbow.x} ${elbow.y}L${handle.x} ${handle.y}`}
        width={5}
        color={SKIN}
      />
      <Outlined
        d={`M${shoulder.x} ${shoulder.y + 3}L${(shoulder.x + elbow.x) / 2} ${(shoulder.y + 3 + elbow.y) / 2}`}
        width={6.5}
        color="var(--lake-deep)"
      />
      <rect x={handle.x - 3} y={handle.y - 8} width={6} height={16} rx={3} fill="var(--ink)" />
      <circle cx={handle.x + 1} cy={handle.y} r={4} fill={SKIN} stroke="var(--ink)" strokeWidth={1.5} />
    </g>
  );
}

/** Head in profile, facing the flywheel, with a winter beanie. */
function Head({ x, y, tilt }: { x: number; y: number; tilt: number }) {
  return (
    <g transform={`translate(${x} ${y}) rotate(${tilt})`} stroke="var(--ink)" strokeLinejoin="round">
      <path d="M9 0A9 9 0 0 1 -7 6L-8 3L-11 2.5L-9 -1A9 9 0 0 1 9 0Z" fill={SKIN} strokeWidth={2} />
      <circle cx={-5} cy={1} r={1.2} fill="var(--ink)" stroke="none" />
      <path d="M-6 5.2l3 -0.4" strokeWidth={1.3} strokeLinecap="round" />
      <path d="M-9 -3C-9 -15 9 -15 9 -3Z" fill="var(--destructive)" strokeWidth={1.8} />
      <rect x={-10.5} y={-5} width={21} height={4.5} rx={2.2} fill="var(--cream)" strokeWidth={1.6} />
      <circle cx={1} cy={-13} r={3.2} fill="var(--cream)" strokeWidth={1.6} />
    </g>
  );
}
