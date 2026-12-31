import { useEffect, useState } from "react";
import { Hourglass } from "lucide-react";
import { useGame } from "@/hooks/game";
import { cn } from "@/lib/utils";
import { t } from "@/i18n";

/** From here on the bar is highlighted. */
const SOON_S = 10;

/** Bar with the time the last player has left; nothing while no countdown runs. */
export function TurnCountdown() {
  const { deadline } = useGame();
  return deadline === undefined ? null : <Bar deadline={deadline} />;
}

function Bar({ deadline }: { deadline: number }) {
  const { view } = useGame();
  const [now, setNow] = useState(() => performance.now());
  useEffect(() => {
    const id = setInterval(() => setNow(performance.now()), 250);
    return () => clearInterval(id);
  }, []);

  const left = Math.max(0, Math.ceil((deadline - now) / 1000));
  const time = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
  const yours = !view.phase.waiting;
  const name = view.players.find((p) => !p.decided)?.name ?? "";
  const soon = left <= SOON_S;
  return (
    <div
      className={cn(
        "border-t-2 border-ink px-3 py-1 text-center text-sm font-bold text-ink",
        yours && soon ? "bg-destructive text-white" : yours ? "bg-st-regatta" : "bg-cream",
      )}
    >
      <p className="flex items-center justify-center gap-1.5" aria-hidden>
        <Hourglass className="size-4 shrink-0" />
        {yours ? (
          <>
            {t("countdown.you")}: <span className="num text-xl leading-none tabular-nums">{time}</span>
          </>
        ) : (
          <span className="truncate tabular-nums">{t("countdown.other", { time, name })}</span>
        )}
      </p>
      {/* Changes only twice, so screen readers do not read every second. */}
      <p className="sr-only" role="status">
        {soon ? t("countdown.soon") : yours ? t("countdown.youStart") : t("countdown.otherStart", { name })}
      </p>
    </div>
  );
}
