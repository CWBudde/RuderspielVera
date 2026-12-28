/**
 * The two games of this app: the Ruderspiel season and the stand-alone "Mord auf der Wanderfahrt",
 * which lives under its own path. The values mirror engine.Config.Mode.
 */
export type GameMode = "" | "mord";

const MORD_PATH = `${import.meta.env.BASE_URL}mord/`;

/** The start page of a game mode. */
export function modePath(mode: GameMode): string {
  return mode === "mord" ? MORD_PATH : import.meta.env.BASE_URL;
}

function modeFromUrl(): GameMode {
  return `${window.location.pathname.replace(/\/+$/, "")}/`.startsWith(MORD_PATH) ? "mord" : "";
}

/** The game this page was opened for; it never changes without a page load. */
export const pageMode: GameMode = modeFromUrl();
