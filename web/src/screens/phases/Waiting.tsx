import { Check, Loader2 } from "lucide-react";
import { useGame } from "@/hooks/game";
import { PhaseFrame } from "@/components/PhaseFrame";
import { InGameWaitingGame } from "@/components/WaitingGame";
import { t, tm } from "@/i18n";

/** The own decision is in: who is still thinking? */
export function Waiting() {
  const { view } = useGame();
  return (
    <PhaseFrame title={tm(view.phase.title)} prompt={t("action.waitingPrompt")}>
      <ul className="flex flex-col gap-2">
        {view.players.map((p) => (
          <li key={p.id} className="flex min-h-12 items-center gap-3 rounded-xl border-2 border-ink bg-cream px-3">
            {p.decided ? <Check className="size-5 text-leaf" /> : <Loader2 className="size-5 animate-spin text-lake" />}
            <span className="font-bold">{p.name}</span>
            <span className="ml-auto text-sm text-muted-foreground">
              {p.decided ? t("action.done") : t("action.thinking")}
            </span>
          </li>
        ))}
      </ul>
      <InGameWaitingGame className="mt-4" />
    </PhaseFrame>
  );
}
