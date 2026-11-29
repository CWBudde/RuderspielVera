import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { multiplayerAvailable, type Session } from "./client";

/** Polling interval while the event stream is connected (only a safety net). */
export const LIVE_POLL_MS = 15_000;
/** Polling interval without a stream (wasm/mock build, no EventSource, stream errored). */
export const FALLBACK_POLL_MS = 2_000;

/** Backoff bounds for reopening a stream the browser closed for good. */
const RECONNECT_MIN_MS = 1_000;
const RECONNECT_MAX_MS = 30_000;

/** URL of the server's event stream; EventSource cannot send headers, so the token goes in the query. */
function eventsUrl(gameId: string, token: string): string {
  return `/api/games/${encodeURIComponent(gameId)}/events?token=${encodeURIComponent(token)}`;
}

/**
 * Listens to GET /api/games/{id}/events (Server-Sent Events) and refetches the game and lobby
 * queries whenever the server reports a change. Returns whether the stream is connected, so
 * callers can poll slowly while it is and fall back to fast polling while it is not.
 * Does nothing for mock sessions, in the wasm build, or when enabled is false.
 */
export function useGameEvents(session: Session | null, enabled = true): boolean {
  const qc = useQueryClient();
  const [connected, setConnected] = useState(false);
  // Bumped to open a fresh EventSource after the browser gave up on the old one.
  const [attempt, setAttempt] = useState(0);
  const backoff = useRef(RECONNECT_MIN_MS);
  const gameId = session?.gameId;
  const token = session?.token;
  const active = enabled && !!session && !session.mock && multiplayerAvailable && typeof EventSource !== "undefined";

  useEffect(() => {
    if (!active || !gameId || !token) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const refresh = () => {
      void qc.invalidateQueries({ queryKey: ["game", gameId] });
      void qc.invalidateQueries({ queryKey: ["lobby", gameId] });
    };
    const es = new EventSource(eventsUrl(gameId, token));
    es.onopen = () => {
      backoff.current = RECONNECT_MIN_MS;
      setConnected(true);
      // Changes between the last fetch and (re)connecting would otherwise go unnoticed.
      refresh();
    };
    // EventSource reconnects on its own after network drops; on a non-200 answer (e.g. a 502
    // during a deploy) it gives up (readyState CLOSED), so reopen it with exponential backoff.
    // Either way, poll fast until it is open again.
    es.onerror = () => {
      setConnected(false);
      if (es.readyState !== EventSource.CLOSED || timer !== undefined) return;
      const delay = backoff.current;
      backoff.current = Math.min(delay * 2, RECONNECT_MAX_MS);
      timer = setTimeout(() => setAttempt((n) => n + 1), delay);
    };
    es.addEventListener("change", () => {
      backoff.current = RECONNECT_MIN_MS;
      refresh();
    });
    return () => {
      clearTimeout(timer);
      es.close();
      setConnected(false);
    };
  }, [active, gameId, token, qc, attempt]);

  return active && connected;
}
