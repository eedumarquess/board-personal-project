// Estilos de página: um JSON por tema em themes/. O nome do arquivo é o id guardado na preferência "tema".
import { contrast, INK } from "./palettes";
import type { CardTypeDef } from "./types";

/** Uma camada de grãos da textura: retângulos espalhados num ladrilho de 128 px. */
export interface Grain {
  count: number;
  colors: string[];
  /** cores que só aparecem de vez em quando */
  rare: string[];
  size: number[];
  long: number[];
}

export interface Theme {
  id: string;
  order: number;
  name: string;
  background: string;
  frame: string;
  texture: Grain[];
  /** paleta de onde saem as cores dos cards novos */
  palette: string;
  /** cor de card novo por tipo; tipo fora daqui usa a cor do próprio tipo */
  cards: Partial<Record<string, string>>;
}

const files = import.meta.glob<Omit<Theme, "id">>("./themes/*.json", { eager: true, import: "default" });

export const THEMES: Theme[] = Object.entries(files)
  .map(([path, theme]) => ({ ...theme, id: path.slice(path.lastIndexOf("/") + 1, -".json".length) }))
  .sort((a, b) => a.order - b.order);

/** O tema escolhido; sem escolha (ou com um que já não existe), o primeiro. */
export const themeOf = (prefs: Record<string, string>): Theme => THEMES.find((t) => t.id === prefs.tema) ?? THEMES[0];

/** Cor com que um card novo desse tipo nasce no tema. */
export const newCardColor = (theme: Theme, def: Pick<CardTypeDef, "type" | "color">) => theme.cards[def.type] ?? def.color;

/** Pontos da grade: claros em fundo escuro, escuros em fundo claro. */
export const dotColor = (background: string) =>
  contrast(background, "#ffffff") > contrast(background, INK) ? "rgba(255,255,255,.4)" : "rgba(27,18,38,.55)";
