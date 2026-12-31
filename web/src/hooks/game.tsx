import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import type { Decision, GameView, PlayerSummary } from "@/api/types.gen";
import { ApiError, getGame, getLog, getSuggestion, submitDecision, type LogResponse, type Session } from "@/api/client";
import { FALLBACK_POLL_MS, LIVE_POLL_MS } from "@/api/useGameEvents";
import { t } from "@/i18n";

/** The payload of a decision; phase ID and kind are added when it is sent. */
export type DecisionInput = Omit<Decision, "phaseId" | "kind">;

/** Completes the player's draft when their countdown runs out; undefined = nothing to submit. */
type FinishTurn = () => Promise<DecisionInput | undefined>;

interface GameContextValue {
  session: Session;
  view: GameView;
  you: PlayerSummary;
  submit: (d: DecisionInput) => void;
  submitting: boolean;
  setView: (v: GameView) => void;
  leave: () => void;
  /** performance.now() at which the last player's time is up; undefined = no countdown. */
  deadline?: number;
  setFinishTurn: (fn: FinishTurn | null) => void;
}

const GameContext = createContext<GameContextValue | null>(null);

/** live: the server's event stream is connected, so polling is only a slow safety net. */
export function useGameQuery(session: Session | null, live = false) {
  return useQuery({
    queryKey: ["game", session?.gameId],
    queryFn: () => getGame(session as Session),
    enabled: !!session,
    retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 3,
    refetchInterval: (q) => (q.state.data?.phase.waiting ? (live ? LIVE_POLL_MS : FALLBACK_POLL_MS) : false),
  });
}

export function GameProvider({
  session,
  view,
  onLeave,
  children,
}: {
  session: Session;
  view: GameView;
  onLeave: () => void;
  children: ReactNode;
}) {
  const qc = useQueryClient();
  const key = useMemo(() => ["game", session.gameId], [session.gameId]);
  const setView = useCallback((v: GameView) => qc.setQueryData(key, v), [qc, key]);

  const mutation = useMutation({
    mutationFn: (d: Decision) => submitDecision(session, d),
    // A game refetch that started before the POST could land after it and overwrite the fresh view.
    onMutate: async () => {
      await qc.cancelQueries({ queryKey: key });
    },
    onSuccess: (v) => {
      setView(v);
      void qc.invalidateQueries({ queryKey: ["log", session.gameId] });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.message : t("common.unknownError");
      toast.error(msg);
      if (err instanceof ApiError && err.status === 409) void qc.invalidateQueries({ queryKey: key });
    },
  });

  const you = view.players.find((p) => p.id === view.you) ?? view.players[0];
  const submit = (d: DecisionInput) => mutation.mutate({ ...d, phaseId: view.phase.id, kind: view.phase.kind });

  // The server sends the time left, not a time of day, so a wrong client clock does not matter.
  const [deadline, setDeadline] = useState<number>();
  useEffect(() => {
    setDeadline(view.turnLeftMs === undefined ? undefined : performance.now() + view.turnLeftMs);
  }, [view]);

  const finishTurn = useRef<FinishTurn | null>(null);
  const setFinishTurn = useCallback((fn: FinishTurn | null) => {
    finishTurn.current = fn;
  }, []);
  const latest = useRef({ phaseId: view.phase.id, open: false, submit });
  useEffect(() => {
    latest.current = { phaseId: view.phase.id, open: !view.phase.waiting && !mutation.isPending, submit };
  });

  // At zero the open phase completes and submits the player's draft, once per phase. Phases without
  // a draft worth keeping register nothing: the server's bot decides a few seconds later.
  const finished = useRef("");
  useEffect(() => {
    if (deadline === undefined) return;
    const id = setTimeout(async () => {
      const { phaseId, open } = latest.current;
      const finish = finishTurn.current;
      if (!open || !finish || finished.current === phaseId) return;
      finished.current = phaseId;
      const d = await finish();
      // The player may have submitted while the proposal was on its way.
      if (d && latest.current.open && latest.current.phaseId === phaseId) latest.current.submit(d);
    }, deadline - performance.now());
    return () => clearTimeout(id);
  }, [deadline]);

  const value: GameContextValue = {
    session,
    view,
    you,
    submit,
    submitting: mutation.isPending,
    setView,
    leave: onLeave,
    deadline,
    setFinishTurn,
  };
  return <GameContext.Provider value={value}>{children}</GameContext.Provider>;
}

export function useGame(): GameContextValue {
  const ctx = useContext(GameContext);
  if (!ctx) throw new Error("useGame outside GameProvider");
  return ctx;
}

/** Registers how the open phase completes the player's draft when their countdown runs out. */
export function useFinishTurn(finish: FinishTurn) {
  const { setFinishTurn } = useGame();
  useEffect(() => {
    setFinishTurn(finish);
    return () => setFinishTurn(null);
  });
}

export function useGameLog() {
  const { session, view } = useGame();
  return useQuery<LogResponse>({
    queryKey: ["log", session.gameId, view.phase.id],
    queryFn: () => getLog(session),
    staleTime: 10_000,
  });
}

export function playerName(view: GameView, id: string): string {
  return view.players.find((p) => p.id === id)?.name ?? id;
}

/**
 * The "auto" proposal for the open training or regatta phase. suggest(draft) keeps what the player has
 * set, as far as the rules allow, and resolves to the completed
 * decision, or undefined after an error (shown as a toast) or when the phase changed meanwhile.
 */
export function useSuggestion() {
  const { session, view } = useGame();
  const [loading, setLoading] = useState(false);
  const { id: phaseId, kind } = view.phase;
  const suggest = useCallback(
    async (draft: DecisionInput): Promise<Decision | undefined> => {
      setLoading(true);
      try {
        const d = await getSuggestion(session, { ...draft, phaseId, kind });
        return d.phaseId === phaseId ? d : undefined;
      } catch (err) {
        toast.error(err instanceof ApiError ? err.message : t("common.unknownError"));
        return undefined;
      } finally {
        setLoading(false);
      }
    },
    [session, phaseId, kind],
  );
  return { suggest, loading };
}
