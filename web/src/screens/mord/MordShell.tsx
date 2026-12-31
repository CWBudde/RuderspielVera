import { useEffect, type CSSProperties } from "react";
import { LogOut, Moon, Sun } from "lucide-react";
import type { MurderView } from "@/api/types.gen";
import { useGame } from "@/hooks/game";
import { LanguageToggle } from "@/components/LanguageToggle";
import { WizardArt } from "@/components/murder";
import { ResumeLink } from "@/components/ResumeLink";
import { TurnCountdown } from "@/components/TurnCountdown";
import { Button } from "@/components/ui/button";
import { MordClipPhase } from "@/screens/mord/MordClipPhase";
import { MordResult } from "@/screens/mord/MordResult";
import { MurderDayPhase } from "@/screens/phases/MurderDayPhase";
import { MurderVotePhase } from "@/screens/phases/MurderVotePhase";
import { Waiting } from "@/screens/phases/Waiting";
import { playerColor } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { t } from "@/i18n";

/** Frame of a running "Mord auf der Wanderfahrt": day or evening, who is still in, and the phase. */
export function MordShell() {
  const { view, session, leave } = useGame();
  const { phase } = view;
  const murder = phase.murder;

  useEffect(() => {
    window.scrollTo({ top: 0 });
  }, [phase.id]);

  if (!murder) return null;
  const over = phase.kind === "gameover";
  const evening = phase.kind === "murdervote";

  return (
    // No tab bar here, so the sticky action bar of PhaseFrame may sit at the bottom edge.
    <div className="min-h-dvh" style={{ "--tabbar": "0.75rem" } as CSSProperties}>
      <header className="sticky top-0 z-30 border-b-2 border-ink bg-navy text-white">
        <div className="mx-auto flex max-w-5xl items-center gap-3 px-3 pt-[calc(var(--safe-top)+0.5rem)] pb-2 md:px-6">
          <WizardArt className="size-11 shrink-0" />
          <div className="min-w-0 flex-1">
            <p className="truncate text-xs font-semibold text-white/75">{t("mord.title")}</p>
            <h1 className="flex items-center gap-1.5 num text-xl leading-none sm:text-2xl">
              {!over && (evening ? <Moon className="size-5" aria-hidden /> : <Sun className="size-5" aria-hidden />)}
              {over ? t("mord.over") : t(evening ? "mord.evening" : "mord.day", { day: murder.day, days: murder.days })}
            </h1>
          </div>
          <LanguageToggle />
          <Button
            variant="ghost"
            size="icon"
            className="text-white hover:bg-white/10 hover:text-white"
            aria-label={t("shell.toStartScreen")}
            onClick={leave}
          >
            <LogOut />
          </Button>
        </div>
        <StillIn murder={murder} />
        <TurnCountdown />
      </header>

      <main className="mx-auto w-full max-w-5xl px-3 pt-4 pb-[calc(var(--safe-bottom)+2rem)] md:px-6">
        <Phase />
        {!over && <ResumeLink session={session} className="mt-6 max-w-sm" />}
      </main>
    </div>
  );
}

function Phase() {
  const { phase } = useGame().view;
  if (phase.kind === "gameover") return <MordResult />;
  if (phase.waiting) return <Waiting />;
  if (phase.kind === "murderclip") return <MordClipPhase key={phase.id} />;
  return phase.kind === "murderday" ? <MurderDayPhase key={phase.id} /> : <MurderVotePhase key={phase.id} />;
}

/** Every player with the number of rowers still in. */
function StillIn({ murder }: { murder: MurderView }) {
  const { view } = useGame();
  return (
    <ul className="mx-auto flex max-w-5xl flex-wrap gap-1.5 px-3 pb-2 md:px-6">
      {view.players.map((p) => {
        const n = murder.people.filter((x) => x.playerId === p.id && !x.out).length;
        return (
          <li
            key={p.id}
            aria-label={t("mord.left", { name: p.name, n })}
            className={cn(
              "inline-flex max-w-full items-center gap-1.5 rounded-full bg-white/15 py-0.5 pr-2 pl-1.5 text-xs font-bold",
              p.id === view.you && "ring-2 ring-white/70",
              n === 0 && "opacity-60",
            )}
          >
            <span
              className="size-3 shrink-0 rounded-full border border-ink"
              style={{ background: playerColor(view.players, p.id) }}
            />
            <span className="max-w-24 truncate">{p.name}</span>
            <span className="num text-base leading-none">{n}</span>
          </li>
        );
      })}
    </ul>
  );
}
