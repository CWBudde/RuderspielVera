import { useCallback, useEffect, useId, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { Pause, Play, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CALM, CRASH_SECONDS, hop, metres, newRun, NORMAL, step, WORLD, type RunnerState } from "@/lib/riverRunner";
import { drawRunner } from "@/lib/riverRunnerDraw";
import { readStorage, writeStorage } from "@/lib/storage";
import { t, useLang } from "@/i18n";

type Mode = "ready" | "running" | "paused" | "over";

const BEST_KEY = "ruderspiel.riverRunner.best";
/** Holding a press this long turns the stroke into lying flat, in ms. */
const LONG_PRESS_MS = 260;
/** After capsizing, presses are ignored this long so a held key does not restart at once, in ms. */
const RESTART_GRACE_MS = 450;
const HOP_KEYS = new Set([" ", "ArrowUp", "w", "W"]);
const DUCK_KEYS = new Set(["ArrowDown", "s", "S"]);

const loadBest = () => Number(readStorage(BEST_KEY)) || 0;
const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/**
 * Skiff sprint: a one-button runner for waiting on other players. Keyboard input only reaches it
 * while it has focus; it pauses when the browser tab or the component is hidden.
 */
export function RiverRunner() {
  const lang = useLang();
  const helpId = useId();
  const [tuning] = useState(() => (reducedMotion() ? CALM : NORMAL));
  const [mode, setMode] = useState<Mode>("ready");
  const [best, setBest] = useState(loadBest);
  const [last, setLast] = useState({ m: 0, record: false });
  const [size, setSize] = useState(0);
  const run = useRef<RunnerState>(newRun(tuning));
  const duck = useRef({ key: false, pointer: false });
  const press = useRef<{ id: number; timer: number } | null>(null);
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
    drawRunner(ctx, s, {
      distance: t("runner.distance", { m: metres(s) }),
      best: t("runner.best", { m: Math.max(bestRef.current, metres(s)) }),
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
      step(s, dt, duck.current.key || duck.current.pointer, tuning, Math.random);
      paint();
      if (s.crash !== null && s.crash >= CRASH_SECONDS) {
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
    if (fresh) run.current = newRun(tuning);
    duck.current = { key: false, pointer: false };
    setMode("running");
    box.current?.focus({ preventScroll: true });
  };

  /** A press: power stroke while playing, otherwise start or restart. */
  const act = () => {
    if (mode === "running") hop(run.current);
    else if (mode === "over" && performance.now() - overAt.current > RESTART_GRACE_MS) begin(true);
    else if (mode !== "over") begin(mode === "ready");
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.target !== e.currentTarget) return; // the overlay buttons handle their own keys
    if (HOP_KEYS.has(e.key) || (e.key === "Enter" && mode !== "running")) {
      e.preventDefault();
      if (!e.repeat) act();
    } else if (DUCK_KEYS.has(e.key)) {
      e.preventDefault();
      duck.current.key = true;
    } else if ((e.key === "Escape" || e.key === "p" || e.key === "P") && mode === "running") {
      setMode("paused");
    }
  };
  const onKeyUp = (e: KeyboardEvent) => {
    if (DUCK_KEYS.has(e.key)) duck.current.key = false;
  };

  const onPointerDown = (e: PointerEvent<HTMLCanvasElement>) => {
    if (press.current || e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    box.current?.focus({ preventScroll: true });
    if (mode !== "running") {
      act();
      return;
    }
    // Lower part of the river: lie flat at once. Elsewhere: power stroke, lie flat if held.
    const rect = e.currentTarget.getBoundingClientRect();
    const low = (e.clientY - rect.top) / rect.height > WORLD.water / WORLD.height;
    if (low) duck.current.pointer = true;
    else hop(run.current);
    const timer = window.setTimeout(() => (duck.current.pointer = true), LONG_PRESS_MS);
    press.current = { id: e.pointerId, timer };
  };
  const endPress = (e: PointerEvent<HTMLCanvasElement>) => {
    if (press.current?.id !== e.pointerId) return;
    window.clearTimeout(press.current.timer);
    press.current = null;
    duck.current.pointer = false;
  };

  return (
    <div className="flex max-w-2xl flex-col gap-2">
      <div
        ref={box}
        role="application"
        tabIndex={0}
        aria-label={t("runner.aria")}
        aria-describedby={helpId}
        onKeyDown={onKeyDown}
        onKeyUp={onKeyUp}
        onBlur={() => (duck.current.key = false)}
        className="relative overflow-hidden rounded-[16px] border-2 border-ink bg-water outline-none focus-visible:ring-4 focus-visible:ring-lake"
      >
        <canvas
          ref={canvas}
          className="block w-full touch-none select-none"
          style={{ aspectRatio: `${WORLD.width} / ${WORLD.height}` }}
          onPointerDown={onPointerDown}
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
            aria-label={t("runner.pause")}
          >
            <Pause />
          </Button>
        ) : (
          <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-2 bg-ink/25">
            {mode === "over" && (
              <p className="num text-4xl leading-none text-white drop-shadow-[0_2px_0_var(--ink)]">
                {t("runner.capsized")}
              </p>
            )}
            {mode === "over" && (
              <p className="rounded-lg bg-cream px-2 py-0.5 text-sm font-bold" role="status">
                {t(last.record ? "runner.newBest" : "runner.result", { m: last.m })}
              </p>
            )}
            {mode === "paused" && <p className="num text-3xl leading-none text-white">{t("runner.paused")}</p>}
            <Button type="button" className="pointer-events-auto" onClick={() => begin(mode !== "paused")}>
              {mode === "over" ? <RotateCcw /> : <Play className="fill-current" />}
              {t(mode === "over" ? "runner.restart" : mode === "paused" ? "runner.resume" : "runner.start")}
            </Button>
          </div>
        )}
      </div>
      <p id={helpId} className="text-sm text-ink/75">
        {t("runner.help")}
      </p>
    </div>
  );
}
