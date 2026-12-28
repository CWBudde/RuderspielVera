import { useState } from "react";
import { LogIn, RotateCcw, Users } from "lucide-react";
import { multiplayerAvailable, type Session } from "@/api/client";
import { LakeScene } from "@/components/LakeScene";
import { LanguageToggle } from "@/components/LanguageToggle";
import { ClothesPeg, WizardArt } from "@/components/murder";
import { Button } from "@/components/ui/button";
import { modePath } from "@/lib/mode";
import { readStorage, writeStorage } from "@/lib/storage";
import { cn } from "@/lib/utils";
import { t, type UiKey } from "@/i18n";

const NAME_KEY = "ruderspiel.name";
const SEAT_OPTIONS = [3, 4, 5, 6];
const CODE_LENGTH = 6;
const RULES: UiKey[] = ["mord.rule.cards", "mord.rule.day", "mord.rule.evening", "mord.rule.size"];
const FIELD =
  "mt-1 h-12 w-full rounded-xl border-2 border-ink bg-white px-3 outline-none focus-visible:ring-4 focus-visible:ring-lake/30";

/** Start page of "Mord auf der Wanderfahrt": open a round, join one, and the rules. */
export function MordStart({
  stored,
  busy,
  onCreateLobby,
  onJoin,
  onResume,
  initialCode,
}: {
  stored: Session | null;
  busy: boolean;
  onCreateLobby: (name: string, seats: number) => void;
  onJoin: (name: string, code: string) => void;
  onResume: () => void;
  /** Join code from an invite link (?join=…). */
  initialCode: string;
}) {
  const [name, setName] = useState(() => readStorage(NAME_KEY) ?? "");
  const [seats, setSeats] = useState(4);
  const [code, setCode] = useState(initialCode);
  const cleanCode = code.replace(/[\s-]/g, "");
  const named = name.trim().length > 0 && !busy;
  const canJoin = named && cleanCode.length === CODE_LENGTH;
  const join = () => {
    writeStorage(NAME_KEY, name.trim());
    onJoin(name.trim(), cleanCode);
  };
  const open = () => {
    writeStorage(NAME_KEY, name.trim());
    onCreateLobby(name.trim(), seats);
  };

  return (
    <div className="flex min-h-dvh flex-col bg-navy">
      <LakeScene className="min-h-[300px] flex-1 md:max-h-[46vw]" imgClassName="object-[50%_88%]">
        {/* Dusk over the same lake. */}
        <div className="absolute inset-0 bg-linear-to-b from-[#101d3a]/90 via-[#1f3a5f]/65 to-[#1f3a5f]/45" />
        <div className="absolute inset-x-0 top-0 px-4 pt-[calc(var(--safe-top)+3.5rem)] text-center">
          <div className="absolute top-[calc(var(--safe-top)+0.75rem)] right-3">
            <LanguageToggle />
          </div>
          <div className="flex items-end justify-center gap-2" aria-hidden>
            <WizardArt className="size-20 md:size-28" />
            <ClothesPeg className="size-10 rotate-12 md:size-14" />
          </div>
          <h1
            className="mx-auto mt-2 max-w-4xl num text-[clamp(2.4rem,10vw,5.5rem)] leading-[0.9] text-white uppercase"
            style={{ WebkitTextStroke: "1.5px var(--ink)", textShadow: "0 4px 0 var(--ink)" }}
          >
            {t("mord.title")}
          </h1>
          <p className="mt-3 inline-block -rotate-1 rounded-full bg-cream px-4 py-1 font-display text-lg font-bold text-navy italic cut-sm">
            {t("mord.tagline")}
          </p>
        </div>
      </LakeScene>

      <main className="relative z-10 border-t-2 border-ink bg-navy px-4 pt-5 pb-[calc(var(--safe-bottom)+1.5rem)]">
        <div className="mx-auto grid w-full max-w-md gap-5 rounded-[20px] bg-cream p-4 cut md:max-w-3xl md:grid-cols-2 md:p-5">
          {multiplayerAvailable ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                // Enter does what the visitor came for: join with an invite code, otherwise open a round.
                if (cleanCode) {
                  if (canJoin) join();
                } else if (named) open();
              }}
            >
              <label htmlFor="name" className="block font-display text-lg font-bold">
                {t("start.nameLabel")}
              </label>
              <input
                id="name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={24}
                autoComplete="nickname"
                placeholder={t("start.namePlaceholder")}
                className={cn(FIELD, "text-base font-semibold")}
              />

              {stored && (
                <Button type="button" size="lg" className="mt-3 w-full" onClick={onResume} disabled={busy}>
                  <RotateCcw /> {t("start.resume")}
                </Button>
              )}

              <p className="mt-4 text-sm font-semibold" id="seats-label">
                {t("lobby.seatsLabel")}
              </p>
              <div role="radiogroup" aria-labelledby="seats-label" className="mt-1 grid grid-cols-4 gap-2">
                {SEAT_OPTIONS.map((n) => (
                  <button
                    key={n}
                    type="button"
                    role="radio"
                    aria-checked={seats === n}
                    onClick={() => setSeats(n)}
                    className={cn(
                      "min-h-11 rounded-xl border-2 border-ink font-bold tabular-nums",
                      seats === n ? "bg-navy text-cream" : "bg-white",
                    )}
                  >
                    {n}
                  </button>
                ))}
              </div>
              <Button
                type="button"
                size="lg"
                variant={initialCode || stored ? "outline" : "default"}
                className="mt-2 w-full"
                disabled={!named}
                onClick={open}
              >
                <Users /> {t("lobby.open")}
              </Button>

              <label htmlFor="join-code" className="mt-5 block text-sm font-semibold">
                {t("lobby.codeLabel")}
              </label>
              <input
                id="join-code"
                value={code}
                onChange={(e) => setCode(e.target.value.toUpperCase())}
                maxLength={8}
                autoCapitalize="characters"
                autoComplete="off"
                spellCheck={false}
                placeholder="K7QM2X"
                className={cn(FIELD, "text-center font-mono text-lg font-bold tracking-[0.3em] uppercase")}
              />
              <Button
                type="button"
                size="lg"
                variant={initialCode ? "default" : "outline"}
                className="mt-2 w-full"
                disabled={!canJoin}
                onClick={join}
              >
                <LogIn /> {t("lobby.join")}
              </Button>
            </form>
          ) : (
            <p className="font-semibold">{t("mord.needsServer")}</p>
          )}

          <section aria-labelledby="rules-heading">
            <h2 id="rules-heading" className="font-display text-lg font-bold">
              {t("mord.rules")}
            </h2>
            <ol className="mt-1 flex list-decimal flex-col gap-2 pl-5 text-sm">
              {RULES.map((k) => (
                <li key={k}>{t(k)}</li>
              ))}
            </ol>
          </section>
        </div>
        <p className="mt-4 text-center">
          <a href={modePath("")} className="inline-flex min-h-11 items-center font-semibold text-cream underline">
            {t("mord.toSeason")}
          </a>
        </p>
      </main>
    </div>
  );
}
