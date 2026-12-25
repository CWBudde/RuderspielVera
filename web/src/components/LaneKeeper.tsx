import { useCallback, useEffect, useId, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { Pause, Play, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CALM, metres, newRun, NORMAL, OUT_SECONDS, steerTowards, step, WORLD, type LaneState } from "@/lib/laneKeeper";
import { drawLane } from "@/lib/laneKeeperDraw";
import { readStorage, writeStorage } from "@/lib/storage";
import { t, useLang } from "@/i18n";

type Mode = "ready" | "running" | "paused" | "over";

const BEST_KEY = "ruderspiel.laneKeeper.best";
/** After a run, presses are ignored this long so a held key does not restart at once, in ms. */
const RESTART_GRACE_MS = 450;
const UP_KEYS = new Set(["ArrowUp", "w", "W"]);
const DOWN_KEYS = new Set(["ArrowDown", "s", "S"]);

const loadBest = () => Number(readStorage(BEST_KEY)) || 0;
const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/**
 * Lane keeper: a steering game for waiting on other players. Keyboard input only reaches it
 * while it has focus; it pauses when the browser tab or the component is hidden.
 */
export function LaneKeeper() {
  const lang = useLang();
  const helpId = useId();
  const [tuning] = useState(() => (reducedMotion() ? CALM : NORMAL));
  const [mode, setMode] = useState<Mode>("ready");
  const [best, setBest] = useState(loadBest);
  const [last, setLast] = useState({ m: 0, record: false });
  const [size, setSize] = useState(0);
  const run = useRef<LaneState>(null!);
  if (run.current === null) run.current = newRun(tuning, Math.random);
  const keys = useRef({ up: false, down: false });
  /** Active press: the boat heads for its height (world units). */
  const press = useRef<{ id: number; y: number } | null>(null);
  const overAt = useRef(0);
  const box = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const bestRef = useRef(best);

  /** Stores the current run as personal best if it is one; returns whether it was. */
  const saveBest = useCallback(() => {
    const m = metres(run.current);
    if (m <= bestRef.current) return false;
    bestRef.current = m;
    setBest(m);
    writeStorage(BEST_KEY, String(m));
    return true;
  }, []);

  const paint = useCallback(() => {
    const c = canvas.current;
    const ctx = c?.getContext("2d");
    if (!c || !ctx) return;
    const scale = c.width / WORLD.width;
    ctx.setTransform(scale, 0, 0, scale, 0, 0);
    const s = run.current;
    drawLane(ctx, s, {
      distance: t("lane.distance", { m: metres(s) }),
      best: t("lane.best", { m: Math.max(bestRef.current, metres(s)) }),
    });
  }, []);

  // Device-pixel-ratio aware canvas that follows the container width.
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => setSize(Math.round(entry.contentRect.width)));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  useEffect(() => {
    const c = canvas.current;
    if (!c || size === 0) return;
    const dpr = Math.min(window.devicePixelRatio || 1, 3);
    c.width = Math.round(size * dpr);
    c.height = Math.round(((size * WORLD.height) / WORLD.width) * dpr);
    paint();
  }, [size, paint]);
  useEffect(paint, [lang, best, paint]);

  // The loop runs only while playing; every other mode shows a still frame.
  useEffect(() => {
    if (mode !== "running") {
      paint();
      return;
    }
    let prev = performance.now();
    let raf = requestAnimationFrame(function frame(now) {
      const dt = Math.min(0.05, (now - prev) / 1000);
      prev = now;
      const s = run.current;
      const steer = press.current
        ? steerTowards(s, press.current.y)
        : Number(keys.current.down) - Number(keys.current.up);
      step(s, dt, steer, tuning, Math.random);
      paint();
      if (s.out !== null && s.out >= OUT_SECONDS) {
        setLast({ m: metres(s), record: saveBest() });
        overAt.current = performance.now();
        setMode("over");
        return;
      }
      raf = requestAnimationFrame(frame);
    });
    return () => cancelAnimationFrame(raf);
  }, [mode, paint, saveBest, tuning]);

  // Pause when the browser tab or this component (AppShell hides inactive tabs) is not visible.
  useEffect(() => {
    const pause = () => setMode((m) => (m === "running" ? "paused" : m));
    const onVisibility = () => document.hidden && pause();
    document.addEventListener("visibilitychange", onVisibility);
    const io = new IntersectionObserver(([entry]) => !entry.isIntersecting && pause());
    if (box.current) io.observe(box.current);
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      io.disconnect();
    };
  }, []);

  // Leaving mid-run (e.g. the phase advanced) still counts towards the record.
  useEffect(
    () => () => {
      saveBest();
    },
    [saveBest],
  );

  const begin = (fresh: boolean) => {
    if (fresh) run.current = newRun(tuning, Math.random);
    keys.current = { up: false, down: false };
    setMode("running");
    box.current?.focus({ preventScroll: true });
  };

  /** Starts, restarts or resumes, whichever fits the current mode. */
  const play = () => {
    if (mode === "over" && performance.now() - overAt.current <= RESTART_GRACE_MS) return;
    begin(mode !== "paused");
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.target !== e.currentTarget) return; // the overlay buttons handle their own keys
    const up = UP_KEYS.has(e.key);
    if (up || DOWN_KEYS.has(e.key)) {
      e.preventDefault();
      if (mode !== "running" && !e.repeat) play();
      keys.current[up ? "up" : "down"] = true;
    } else if (e.key === " " || e.key === "Enter") {
      e.preventDefault();
      if (mode !== "running" && !e.repeat) play();
    } else if ((e.key === "Escape" || e.key === "p" || e.key === "P") && mode === "running") {
      setMode("paused");
    }
  };
  const onKeyUp = (e: KeyboardEvent) => {
    if (UP_KEYS.has(e.key)) keys.current.up = false;
    if (DOWN_KEYS.has(e.key)) keys.current.down = false;
  };

  const pointerY = (e: PointerEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    return ((e.clientY - rect.top) / rect.height) * WORLD.height;
  };
  const onPointerDown = (e: PointerEvent<HTMLCanvasElement>) => {
    if (press.current || e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    box.current?.focus({ preventScroll: true });
    if (mode !== "running") play();
    press.current = { id: e.pointerId, y: pointerY(e) };
  };
  const onPointerMove = (e: PointerEvent<HTMLCanvasElement>) => {
    if (press.current?.id === e.pointerId) press.current.y = pointerY(e);
  };
  const endPress = (e: PointerEvent<HTMLCanvasElement>) => {
    if (press.current?.id === e.pointerId) press.current = null;
  };

  return (
    <div className="flex max-w-2xl flex-col gap-2">
      <div
        ref={box}
        role="application"
        tabIndex={0}
        aria-label={t("lane.aria")}
        aria-describedby={helpId}
        onKeyDown={onKeyDown}
        onKeyUp={onKeyUp}
        onBlur={() => (keys.current = { up: false, down: false })}
        className="relative overflow-hidden rounded-[16px] border-2 border-ink bg-water outline-none focus-visible:ring-4 focus-visible:ring-lake"
      >
        <canvas
          ref={canvas}
          className="block w-full touch-none select-none"
          style={{ aspectRatio: `${WORLD.width} / ${WORLD.height}` }}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={endPress}
          onPointerCancel={endPress}
          onContextMenu={(e) => e.preventDefault()}
          aria-hidden
        />
        {mode === "running" ? (
          <Button
            type="button"
            variant="outline"
            size="icon"
            className="absolute top-2 left-2 size-9 bg-cream/90"
            onClick={() => setMode("paused")}
            aria-label={t("lane.pause")}
          >
            <Pause />
          </Button>
        ) : (
          <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-2 bg-ink/25">
            {mode === "over" && (
              <p className="num text-4xl leading-none text-white drop-shadow-[0_2px_0_var(--ink)]">{t("lane.out")}</p>
            )}
            {mode === "over" && (
              <p className="rounded-lg bg-cream px-2 py-0.5 text-sm font-bold" role="status">
                {t(last.record ? "lane.newBest" : "lane.result", { m: last.m })}
              </p>
            )}
            {mode === "paused" && <p className="num text-3xl leading-none text-white">{t("lane.paused")}</p>}
            <Button type="button" className="pointer-events-auto" onClick={() => begin(mode !== "paused")}>
              {mode === "over" ? <RotateCcw /> : <Play className="fill-current" />}
              {t(mode === "over" ? "lane.restart" : mode === "paused" ? "lane.resume" : "lane.start")}
            </Button>
          </div>
        )}
      </div>
      <p id={helpId} className="text-sm text-ink/75">
        {t("lane.help")}
      </p>
    </div>
  );
}
