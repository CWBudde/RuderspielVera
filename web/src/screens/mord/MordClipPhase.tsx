import { useState } from "react";
import { Check, UserX } from "lucide-react";
import { useGame } from "@/hooks/game";
import { ownMurderer, personName, PersonRow, placeLabel } from "@/components/murder";
import { PhaseFrame } from "@/components/PhaseFrame";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { t, tm } from "@/i18n";

/**
 * Between day and evening the murderer picks who sees the clothes peg. Everybody else gets the same
 * screen with a harmless question, so nobody can tell from a phone or from waiting who the murderer
 * is. Keep both versions alike: same layout, same colours, only the wording differs.
 */
export function MordClipPhase() {
  const { view, you, submit, submitting } = useGame();
  const { phase, players } = view;
  const murder = phase.murder;
  const clip = murder?.clip;
  // undefined = nothing chosen yet, [] = deliberately nobody
  const [picked, setPicked] = useState<string[] | undefined>();
  if (!murder || !clip) return null;

  const murderer = !!ownMurderer(murder, you.id);
  const people = murder.people.filter((p) => clip.candidates.includes(p.rowerId));
  const toggle = (id: string) => {
    const now = picked ?? [];
    if (now.includes(id)) setPicked(now.filter((x) => x !== id));
    else setPicked([...now, id].slice(-clip.max));
  };

  return (
    <PhaseFrame
      title={tm(phase.title)}
      prompt={t("mord.clip.where", { rower: personName(players, clip.rowerId), place: placeLabel(clip.place) })}
      footer={
        <div className="flex items-center gap-2">
          <p className="min-w-0 flex-1 truncate pl-1 font-bold" aria-live="polite">
            {picked === undefined
              ? t("murder.pickOne")
              : picked.map((id) => personName(players, id)).join(", ") || t("mord.clip.nobody")}
          </p>
          <Button size="lg" onClick={() => submit({ clipIds: picked ?? [] })} disabled={!picked || submitting}>
            <Check /> {t("common.confirm")}
          </Button>
        </div>
      }
    >
      <h3 className="num text-xl">{t(murderer ? "mord.clip.show" : "mord.clip.watch")}</h3>
      <p className="text-sm text-ink/75">{t(murderer ? "mord.clip.showHint" : "mord.clip.watchHint")}</p>
      <ul className="mt-2 grid gap-1.5 md:grid-cols-2">
        {people.map((p) => {
          const on = !!picked?.includes(p.rowerId);
          return (
            <li key={p.rowerId}>
              <button type="button" aria-pressed={on} onClick={() => toggle(p.rowerId)} className="w-full rounded-xl">
                <PersonRow person={p} players={players} className={cn(on && "bg-st-training ring-4 ring-ink/80")} />
              </button>
            </li>
          );
        })}
        <li>
          <button
            type="button"
            aria-pressed={picked?.length === 0}
            onClick={() => setPicked([])}
            className={cn(
              "flex min-h-13 w-full items-center gap-2 rounded-xl border-2 border-ink bg-cream p-1 pr-2 text-left font-bold",
              picked?.length === 0 && "bg-st-training ring-4 ring-ink/80",
            )}
          >
            <UserX className="mx-2 size-6 shrink-0" /> {t("mord.clip.nobody")}
          </button>
        </li>
      </ul>
    </PhaseFrame>
  );
}
