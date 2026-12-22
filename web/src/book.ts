// Os cadernos do cabeçalho: uma caixa em perspectiva oblíqua, calculada pixel a pixel na cor da capa.
// A capa fica de frente; a espessura (as folhas) aparece à direita e embaixo.

const W = 22;
const H = 27;
const DEPTH = 5;
const SHADE = 5;

export const BOOK_W = W + DEPTH + 2;
export const BOOK_H = H + DEPTH + 2;

const INK = "#120c1c";
const GOLD = "#d9a336";

export type Grid = (string | null)[][];

const grid = (w: number, h: number, at: (x: number, y: number) => string | null): Grid =>
  Array.from({ length: h }, (_, y) => Array.from({ length: w }, (_, x) => at(x, y)));

/** Mistura duas cores #rrggbb; `k` é quanto entra da segunda. */
export function mix(a: string, b: string, k: number): string {
  const part = (c: string, i: number) => parseInt(c.slice(1 + i * 2, 3 + i * 2), 16);
  return `#${[0, 1, 2].map((i) => Math.round(part(a, i) * (1 - k) + part(b, i) * k).toString(16).padStart(2, "0")).join("")}`;
}

// o olho fica na metade de baixo, a que sobra à vista quando o caderno está pendurado
const eyeX = 12;
const eyeY = 18;
/** Folga até a pálpebra naquele pixel; negativa fora do olho. */
const lid = (x: number, y: number) => 4 * (1 - ((x - eyeX) / 7) ** 2) - Math.abs(y - eyeY);

const onCover = (x: number, y: number) => x >= 0 && x < W && y >= 0 && y < H;

function cover(x: number, y: number, color: string): string {
  if (x === 0 || y === 0) return mix(color, "#ffffff", 0.28);
  if (x === W - 1 || y === H - 1) return mix(color, INK, 0.3);
  if ((x > W - 5 && y > H - 5 && x + y > W + H - 7) || (x > W - 5 && y < 4 && x - y > W - 5)) return GOLD; // cantoneiras
  if (x === 3) return mix(color, INK, 0.55); // vinco da lombada
  if (x < 3) return mix(color, INK, 0.15);
  const gap = lid(x, y);
  if (gap > -1 && Math.abs(x - eyeX) < 7) {
    if (gap < 0) return mix(color, GOLD, 0.45);
    return y === eyeY ? GOLD : mix(color, INK, 0.35);
  }
  return (x * 7 + y * 13) % 23 === 0 ? mix(color, "#ffffff", 0.07) : color;
}

function solid(x: number, y: number, color: string): string | null {
  if (onCover(x, y)) return cover(x, y, color);
  for (let k = 1; k <= DEPTH; k++) {
    if (!onCover(x - k, y - k)) continue;
    if (k === DEPTH) return mix(color, INK, 0.55); // capa de trás
    if (x - k !== W - 1) return k % 2 ? "#a8976f" : "#85754f"; // folhas, embaixo
    if (Math.abs(y - k - 11) < 2) return Math.abs(y - k - 11) < 1 && k === 2 ? INK : GOLD; // fecho
    return k % 2 ? "#e9dcb8" : "#c4b48c"; // folhas, no lado
  }
  return null;
}

/** O caderno fechado, com contorno. */
export const bookGrid = (color: string): Grid =>
  grid(BOOK_W, BOOK_H, (px, py) => {
    const at = (dx: number, dy: number) => solid(px - 1 + dx, py - 1 + dy, color);
    return at(0, 0) ?? (at(1, 0) || at(-1, 0) || at(0, 1) || at(0, -1) ? INK : null);
  });

/** Só o olho aberto, para pôr por cima. */
export const eyeGrid = (): Grid =>
  grid(BOOK_W, BOOK_H, (px, py) => {
    const x = px - 1;
    const y = py - 1;
    const gap = lid(x, y);
    const dx = Math.abs(x - eyeX);
    if (gap <= -1 || dx >= 7) return null;
    if (gap < 0) return GOLD;
    if (dx === 0) return INK;
    if (dx < 4) return x < eyeX && y < eyeY - 1 ? "#e4ff9a" : "#9be03f";
    return "#4c7a1e";
  });

/** A sombra: cheia perto do caderno, quadriculada na ponta. */
export const shadowGrid = (): Grid =>
  grid(BOOK_W + SHADE, BOOK_H + SHADE, (px, py) => {
    for (let k = DEPTH; k <= DEPTH + SHADE; k++) {
      if (onCover(px - 1 - k, py - 1 - k)) return k < DEPTH + 3 || (px + py) % 2 ? INK : null;
    }
    return null;
  });
