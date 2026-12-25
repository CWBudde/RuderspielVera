import { Check, Loader2 } from "lucide-react";
import { useGame } from "@/hooks/game";
import { PhaseFrame } from "@/components/PhaseFrame";
import { InGameWaitingGame } from "@/components/WaitingGame";
import type { Tab } from "@/screens/AppShell";
import { AckPhase } from "@/screens/phases/AckPhase";
import { EventReveal, EreignisReveal } from "@/screens/phases/RevealPhases";
import { ResultAck } from "@/screens/phases/ResultAck";
import { TrainingPhase } from "@/screens/phases/TrainingPhase";
import { SelectionPhase } from "@/screens/phases/SelectionPhase";
import { SwapPhase } from "@/screens/phases/SwapPhase";
import { RegattaPhase } from "@/screens/phases/RegattaPhase";
import { DraftPhase } from "@/screens/phases/DraftPhase";
import { MurderDayPhase } from "@/screens/phases/MurderDayPhase";
import { MurderResult } from "@/screens/phases/MurderResult";
import { MurderVotePhase } from "@/screens/phases/MurderVotePhase";
import { GameOver } from "@/screens/phases/GameOver";
import { t, tm } from "@/i18n";

export function ActionScreen({ onShowTab }: { onShowTab: (t: Tab) => void }) {
  const { view } = useGame();
  const { phase } = view;
  if (phase.waiting && phase.kind !== "draft") return <Waiting />;

  switch (phase.kind) {
    case "ack":
      if (phase.stage === "result" && view.lastResult) return <ResultAck key={phase.id} />;
      if (phase.stage === "event") return <EventReveal key={phase.id} />;
      if (phase.stage === "ereignis") return <EreignisReveal key={phase.id} />;
      if (phase.stage === "murder") return <MurderResult key={phase.id} />;
      return <AckPhase key={phase.id} onShowTab={onShowTab} />;
    case "murderday":
      return <MurderDayPhase key={phase.id} />;
    case "murdervote":
      return <MurderVotePhase key={phase.id} />;
    case "training":
      return <TrainingPhase key={phase.id} />;
    case "selection":
      return <SelectionPhase key={phase.id} />;
    case "eventswap":
      return <SwapPhase key={phase.id} />;
    case "regatta":
      return <RegattaPhase key={phase.id} />;
    case "draft":
      return <DraftPhase key={phase.id} />;
    case "gameover":
      return <GameOver />;
    default:
      return <AckPhase key={phase.id} onShowTab={onShowTab} />;
  }
}

function Waiting() {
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
