// Lógica pura do quadro: câmera, arrumação, datas e falas. Sem React, testada no Vitest.
import type { BoardState, Camera, Card, CardTypeDef } from "./types";

export const ZOOM_MIN = 0.25;
export const ZOOM_MAX = 2;
export const MIN_W = 180;
export const MIN_H = 130;

// ---------------------------------------------------------------- grade

export const GRID = 20;

/** Passo do encaixe: a grade ligada usa GRID, desligada só arredonda para inteiro. */
export const gridStep = (prefs: Record<string, string>) => (prefs.grade === "0" ? 1 : GRID);

export const snap = (v: number, step: number) => Math.round(v / step) * step;

const snapUp = (v: number, step: number) => Math.ceil(v / step) * step;

export type Edge = "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw";
type Rect = Pick<Card, "x" | "y" | "w" | "h">;

/** Card depois de puxar uma borda por (dx, dy): a borda puxada encaixa, a oposta não sai do lugar. */
export function resizeRect(c: Rect, edge: Edge, dx: number, dy: number, step: number): Rect {
  const minW = snapUp(MIN_W, step);
  const minH = snapUp(MIN_H, step);
  let { x, y, w, h } = c;
  if (edge.includes("e")) w = Math.max(minW, snap(c.x + c.w + dx, step) - c.x);
  if (edge.includes("s")) h = Math.max(minH, snap(c.y + c.h + dy, step) - c.y);
  if (edge.includes("w")) {
    x = Math.min(c.x + c.w - minW, snap(c.x + dx, step));
    w = c.x + c.w - x;
  }
  if (edge.includes("n")) {
    y = Math.min(c.y + c.h - minH, snap(c.y + dy, step));
    h = c.y + c.h - y;
  }
  return { x, y, w, h };
}

/** Tamanhos prontos do menu do card, em cima do tamanho padrão do tipo. */
export const SIZES = [
  { id: "P", name: "Pequeno", factor: 0.8 },
  { id: "M", name: "Médio", factor: 1 },
  { id: "G", name: "Grande", factor: 1.4 },
] as const;

export const sizeOf = (def: Pick<Card, "w" | "h">, factor: number, step: number) => ({
  w: Math.max(snapUp(MIN_W, step), snap(def.w * factor, step)),
  h: Math.max(snapUp(MIN_H, step), snap(def.h * factor, step)),
});

// ---------------------------------------------------------------- câmera

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Aproxima ou afasta mantendo parado o ponto (px, py) da tela. */
export function zoomAt(cam: Camera, factor: number, px: number, py: number): Camera {
  const z = clamp(cam.z * factor, ZOOM_MIN, ZOOM_MAX);
  const k = z / cam.z;
  return { x: px - (px - cam.x) * k, y: py - (py - cam.y) * k, z };
}

/** Câmera que mostra todos os cards na tela (vw × vh). */
export function fitCamera(cards: Pick<Card, "x" | "y" | "w" | "h">[], vw: number, vh: number, min = ZOOM_MIN): Camera {
  if (!cards.length) return { x: 0, y: 0, z: 1 };
  const x0 = Math.min(...cards.map((c) => c.x)) - 30;
  const y0 = Math.min(...cards.map((c) => c.y)) - 95;
  const x1 = Math.max(...cards.map((c) => c.x + c.w)) + 30;
  const y1 = Math.max(...cards.map((c) => c.y + c.h)) + 40;
  const z = Math.max(min, Math.min(1.1, vw / (x1 - x0), vh / (y1 - y0)));
  return {
    x: Math.max(0, (vw - (x1 - x0) * z) / 2) - x0 * z,
    y: Math.max(0, (vh - (y1 - y0) * z) / 2) - y0 * z,
    z,
  };
}

export const toWorld = (cam: Camera, sx: number, sy: number) => ({ x: (sx - cam.x) / cam.z, y: (sy - cam.y) / cam.z });

export function validCamera(v: unknown): v is Camera {
  const c = v as Camera;
  return !!c && [c.x, c.y, c.z].every(Number.isFinite) && c.z >= ZOOM_MIN && c.z <= ZOOM_MAX;
}

// ---------------------------------------------------------------- arrumação

/** Arruma os cards em colunas sem sobrepor, dos mais altos para os mais baixos. */
export function tidy(cards: Pick<Card, "id" | "w" | "h">[], maxWidth: number, step = 1): Map<string, { x: number; y: number }> {
  const max = Math.max(1100, maxWidth);
  const gap = 30;
  const placed: { x: number; y: number; w: number; h: number }[] = [];
  const out = new Map<string, { x: number; y: number }>();
  for (const c of [...cards].sort((a, b) => b.h - a.h || a.id.localeCompare(b.id))) {
    let best: { x: number; y: number } | null = null;
    for (const x of [40, ...placed.map((p) => snapUp(p.x + p.w + gap, step))]) {
      if (x + c.w > max && x > 40) continue;
      const y = snapUp(Math.max(40, ...placed.filter((p) => x < p.x + p.w + gap && x + c.w + gap > p.x).map((p) => p.y + p.h + gap + 30)), step);
      if (!best || y < best.y || (y === best.y && x < best.x)) best = { x, y };
    }
    const pos = best ?? { x: 40, y: 40 };
    placed.push({ ...pos, w: c.w, h: c.h });
    out.set(c.id, pos);
  }
  return out;
}

/** Inclinação leve depois de soltar um card, como papel preso à mão. */
export const restTilt = (rand: number) => Math.round((rand * 3 - 1.5) * 10) / 10;

// ---------------------------------------------------------------- datas (AAAA-MM-DD, sem fuso)

const utc = (iso: string) => new Date(iso + "T00:00:00Z");

export function addDays(iso: string, n: number): string {
  const d = utc(iso);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

export const daysBetween = (from: string, to: string) => Math.round((utc(to).getTime() - utc(from).getTime()) / 864e5);

/** "2026-12" mais n meses. */
export function addMonths(month: string, n: number): string {
  const d = utc(`${month}-01`);
  d.setUTCMonth(d.getUTCMonth() + n);
  return d.toISOString().slice(0, 7);
}

/** Todos os dias de um mês "2026-12". */
export const monthDays = (month: string): string[] =>
  Array.from({ length: daysBetween(`${month}-01`, `${addMonths(month, 1)}-01`) }, (_, i) => addDays(`${month}-01`, i));

export const formatDay = (iso: string, options: Intl.DateTimeFormatOptions) =>
  utc(iso).toLocaleDateString("pt-BR", { ...options, timeZone: "UTC" });

export interface DueInfo {
  label: string;
  tone: "late" | "soon" | "";
  month: string;
  day: number;
}

export function dueInfo(due: string, today: string): DueInfo {
  const d = daysBetween(today, due);
  const label =
    d < -1 ? `Atrasado há ${-d} dias`
    : d === -1 ? "Venceu ontem"
    : d === 0 ? "Vence hoje"
    : d === 1 ? "Vence amanhã"
    : `Faltam ${d} dias`;
  const date = utc(due);
  return {
    label,
    tone: d < 0 ? "late" : d <= 3 ? "soon" : "",
    month: date.toLocaleDateString("pt-BR", { month: "short", timeZone: "UTC" }).replace(".", ""),
    day: date.getUTCDate(),
  };
}

/** Os últimos 14 dias (o último é hoje), marcando os que têm registro. */
export const pawDays = (today: string, days: string[]) => {
  const set = new Set(days);
  return Array.from({ length: 14 }, (_, i) => set.has(addDays(today, i - 13)));
};

export interface WeekDay {
  day: string;
  letter: string;
  label: string;
}

/** Os últimos 7 dias, o último é hoje: as colunas do card Hábitos. */
export const lastWeek = (today: string): WeekDay[] =>
  Array.from({ length: 7 }, (_, i) => {
    const day = addDays(today, i - 6);
    const date = utc(day);
    return {
      day,
      letter: "DSTQQSS"[date.getUTCDay()],
      label: date.toLocaleDateString("pt-BR", { weekday: "long", day: "numeric", month: "long", timeZone: "UTC" }),
    };
  });

export function greeting(hour: number, name: string): string {
  const g = hour < 5 ? "Boa madrugada" : hour < 12 ? "Bom dia" : hour < 18 ? "Boa tarde" : "Boa noite";
  return name ? `${g}, ${name}` : g;
}

export const mmss = (s: number) => `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;

export function level(xp: number) {
  return { level: Math.floor(xp / 100) + 1, inLevel: xp % 100 };
}

/** Post-it e polaroid não mostram o nome padrão no topo. */
export const titleOf = (c: Pick<Card, "type" | "title">, types: Pick<CardTypeDef, "type" | "name">[]) =>
  (c.type === "nota" || c.type === "foto") && c.title === types.find((t) => t.type === c.type)?.name ? "" : c.title;

// ---------------------------------------------------------------- gatos

export interface CatConfig {
  name: string;
  coat: string;
}

/** Lê "Nome:#cor,Nome:#cor"; vazio ou inválido cai nos gatos padrão. */
export function parseCats(raw: string | undefined): CatConfig[] {
  const fallback = [
    { name: "Miau", coat: "#8a6440" },
    { name: "Pixel", coat: "#8b909e" },
  ];
  const cats = (raw ?? "")
    .split(",")
    .map((p) => p.trim().split(":"))
    .filter(([n, c]) => n && /^#[0-9a-fA-F]{6}$/.test(c ?? ""))
    .map(([name, coat]) => ({ name: name.trim().slice(0, 20), coat }));
  return cats.length ? cats.slice(0, 4) : fallback;
}

/** O card em que um gato sobe para dançar enquanto a música toca. */
export const stageOf = (cards: Pick<Card, "id" | "type">[], playing: boolean) => (playing ? cards.find((c) => c.type === "tocador")?.id : undefined);

export type CatMove = "pular" | "andar" | "lamber" | "visitar" | "dormir";

/** O que o gato faz quando cansa de ficar sentado; r em [0, 1). De noite, metade das vezes é sono. */
export function catMove(r: number, night = false): CatMove {
  if (night) {
    if (r < 0.5) return "dormir";
    r = (r - 0.5) * 2;
  }
  return r < 0.28 ? "pular" : r < 0.52 ? "andar" : r < 0.68 ? "lamber" : r < 0.82 ? "visitar" : "dormir";
}

export function catLines(name: string, s: BoardState, index: number): string[] {
  const open = s.tasks.filter((t) => t.status === "aberta" && !t.due).length;
  const late = s.tasks.filter((t) => t.status === "aberta" && t.due && t.due < s.today).length;
  return [
    open ? `Faltam ${open} missões. Começa pela menor.` : "Missões zeradas. Agora carinho.",
    late ? `Tem ${late} prazo atrasado. Eu vi.` : "Nenhum prazo atrasado. Suspeito.",
    s.english.doneToday ? "Inglês feito. Aprovado." : "E o inglês de hoje?",
    s.studied.streak > 1 ? `${s.studied.streak} dias de estudo seguidos. Respeito.` : "Um entregável hoje já conta.",
    index % 2 === 0 ? `Commit pequeno. Soneca grande. — ${name}` : "datetime sem fuso? Não aqui.",
  ];
}
