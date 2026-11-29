import { useState } from "react";
import { ChevronDown, Gamepad2 } from "lucide-react";
import { RiverRunner } from "@/components/RiverRunner";
import { useGame } from "@/hooks/game";
import { readStorage, writeStorage } from "@/lib/storage";
import { cn } from "@/lib/utils";
import { t } from "@/i18n";

const OPEN_KEY = "ruderspiel.riverRunner.open";

/**
 * Collapsible mini game for waiting on other players. Closed by default; the choice is
 * remembered, so a player who likes it finds it open in the next waiting phase. Unmounting it
 * (the phase advanced) stops the game.
 */
export function WaitingGame({ className }: { className?: string }) {
  const [open, setOpen] = useState(() => readStorage(OPEN_KEY) === "1");
  const toggle = () => {
    setOpen(!open);
    writeStorage(OPEN_KEY, open ? null : "1");
  };
  return (
    <section className={cn("rounded-xl border-2 border-ink bg-cream", className)}>
      <button
        type="button"
        onClick={toggle}
        aria-expanded={open}
        className="flex min-h-12 w-full items-center gap-2 rounded-xl px-3 text-left font-display text-lg font-bold"
      >
        <Gamepad2 className="size-5 text-lake" aria-hidden />
        <span className="flex-1">{t("runner.toggle")}</span>
        <ChevronDown className={cn("size-5 transition-transform", open && "rotate-180")} aria-hidden />
      </button>
      {open && (
        <div className="px-3 pb-3">
          <RiverRunner />
        </div>
      )}
    </section>
  );
}

/**
 * The mini game for any in-game waiting state (after submitting, or while another player drafts).
 * Shown only with other humans at the table: in solo games the bots answer instantly.
 */
export function InGameWaitingGame({ className }: { className?: string }) {
  const { view } = useGame();
  const humans = view.players.filter((p) => !p.isBot).length;
  if (!view.phase.waiting || view.phase.kind === "gameover" || humans < 2) return null;
  return <WaitingGame className={className} />;
}
