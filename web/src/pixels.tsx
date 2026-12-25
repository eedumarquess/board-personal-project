// Pixel art: cada caractere do mapa é um pixel da paleta.
import type { Grid } from "./book";
import type { Theme } from "./themes";

type Palette = Record<string, string>;

export function pixelSvg(map: string[], pal: Palette): string {
  const w = map[0].length;
  const h = map.length;
  const rects = map.flatMap((row, y) =>
    [...row].map((ch, x) => (pal[ch] ? `<rect x="${x}" y="${y}" width="1.04" height="1.04" fill="${pal[ch]}"/>` : "")),
  );
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}">${rects.join("")}</svg>`;
}

export function Pixels({ map, pal }: { map: string[]; pal: Palette }) {
  // um <path> por cor: o navegador redesenha poucos nós a cada quadro
  return (
    <svg viewBox={`0 0 ${map[0].length} ${map.length}`} aria-hidden="true">
      {Object.entries(pal).map(([key, color]) => (
        <path key={key} fill={color} d={map.flatMap((row, y) => [...row].map((ch, x) => (ch === key ? `M${x} ${y}h1.04v1.04h-1.04z` : ""))).join("")} />
      ))}
    </svg>
  );
}

const PAW = ["..##.##..", "..##.##..", "##.....##", "##.###.##", "..#####..", ".#######.", ".#######.", "..##.##.."];
export const pawUrl = `url("data:image/svg+xml,${encodeURIComponent(pixelSvg(PAW, { "#": "#1b1226" }))}")`;

// Cada pose tem um ou dois quadros de 16x13; o CSS alterna entre eles.
const SIT = [
  ".kk......kk.....",
  ".kpk....kpk.....",
  ".kaakkkkaak.....",
  ".kaaawwaaak.....",
  ".kaeawwaeak.....",
  ".kawwnnwwak.....",
  "..kwwwwwwk......",
  "..kawwwwak..kk..",
  ".kaawwwwaak.kak.",
  ".kaawwwwaak.kak.",
  ".kawwaawwakkaak.",
  ".kwwkkkkwwkaak..",
  "..kk....kk.kk...",
];
// mesmo gato, com o rabo para o lado
const SIT_TAIL = [...SIT.slice(0, 7), "..kawwwwak...kk.", ".kaawwwwaak..kak", ".kaawwwwaak..kak", ".kawwaawwakkkaak", ".kwwkkkkwwkaaak.", "..kk....kk.kkk.."];

// de lado, olhando para a direita
const BODY = [
  "................",
  "................",
  "..........k...k.",
  ".kk......kpk.kpk",
  "kaak.....kaakaak",
  ".kak.....kaeaeak",
  "..kak....kaawnwk",
  "..kakkkkkkkwwwk.",
  "...kaaaaaaaakk..",
  "...kaawwwwaak...",
  "...kakkkkkkak...",
];
const WALK_A = [...BODY, "..kwk.kk..kwk...", "..kk.......kk..."];
const WALK_B = [...BODY, "....kwk..kwk....", "....kk...kk....."];

// enrolado, de olhos fechados
const SLEEP = [
  "................",
  "................",
  "................",
  "................",
  "................",
  ".kk...kk........",
  ".kpkkkpk........",
  ".kaaaaakkkkkk...",
  "kaaaaaaakaaaaak.",
  "kakkakkakaaaaaak",
  "kawwnwwakaaaaaak",
  ".kwwwwkkkkkkaaak",
  "..kkkkkkkkkkkkk.",
];

// olhos fechados de satisfação
const happy = (map: string[]) => map.map((row, y) => (y === 4 ? ".kakkwwkkak....." : row));

// lambendo a pata
const LICK_A = [...happy(SIT).slice(0, 5), ".kawwnnkaak.....", "..kwwwwpkaak....", "..kawwwkaak.kk..", ...SIT.slice(8)];
const LICK_B = [...happy(SIT).slice(0, 5), ".kawwnnwwak.....", "..kwwwpkkkk.....", "..kawwkaakk.kk..", ...SIT.slice(8)];

// espreguiçando: peito no chão, traseiro e rabo para o alto
const STRETCH = [
  "................",
  "................",
  "kk..............",
  "kak.............",
  ".kak............",
  "..kakkk.........",
  "..kaaaakk.k...k.",
  "..kaaaaaakkpkkpk",
  "..kaakaaaakaaaak",
  "..kak.kaaakkakkk",
  ".kak...kaaaawwnk",
  ".kwk....kkkwwwwk",
  ".kk...kwwwkkkkk.",
];

// de fone, para o card Tocador
const phones = (map: string[]) => [map[0], ".kpkhhhhkpk.....", map[2], "hkaaawwaaakh....", "hkaeawwaeakh....", ...map.slice(5)];

export const CAT_POSES = {
  sentado: [SIT, SIT_TAIL],
  andando: [WALK_A, WALK_B],
  brincando: [WALK_A, WALK_B],
  dormindo: [SLEEP],
  lambendo: [LICK_A, LICK_B],
  esticando: [STRETCH],
  carinho: [happy(SIT), happy(SIT_TAIL)],
  dancando: [phones(SIT), phones(SIT_TAIL)],
};

export const CatSprite = ({ coat, pose }: { coat: string; pose: keyof typeof CAT_POSES }) => (
  <div className="sprite">
    {CAT_POSES[pose].map((map, i) => (
      <Pixels key={`${pose}-${i}`} map={map} pal={{ k: "#1b1226", a: coat, w: "#fff", e: "#8ccf3f", n: "#ef8fa0", p: "#f4b4bd", h: "#c92f45" }} />
    ))}
  </div>
);

const GEAR = ["...###...", ".#.###.#.", ".#######.", "###...###", "###...###", "###...###", ".#######.", ".#.###.#.", "...###..."];
export const GearIcon = () => <Pixels map={GEAR} pal={{ "#": "#1b1226" }} />;

/** Desenha uma grade de cores num PNG: um nó só na tela, em vez de um por pixel. */
export function gridUrl(cells: Grid): string {
  const cv = document.createElement("canvas");
  cv.width = cells[0].length;
  cv.height = cells.length;
  const g = cv.getContext("2d");
  if (!g) return "";
  cells.forEach((row, y) =>
    row.forEach((color, x) => {
      if (!color) return;
      g.fillStyle = color;
      g.fillRect(x, y, 1, 1);
    }),
  );
  return cv.toDataURL();
}

/** Textura do fundo do tema: grãos desenhados uma vez num canvas pequeno e repetido. */
export function pageTexture(theme: Pick<Theme, "background" | "texture">): string {
  const cv = document.createElement("canvas");
  cv.width = cv.height = 128;
  const g = cv.getContext("2d");
  if (!g) return "";
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  g.fillStyle = theme.background;
  g.fillRect(0, 0, 128, 128);
  for (const grain of theme.texture) {
    const all = [...grain.colors, ...grain.rare];
    for (let i = 0; i < grain.count; i++) {
      // um grão em cada nove pode sair nas cores raras
      g.fillStyle = all[Math.floor(rnd() * (i % 9 ? grain.colors.length : all.length))];
      const x = Math.floor(rnd() * 64) * 2;
      const y = Math.floor(rnd() * 64) * 2;
      const [w, h] = rnd() > 0.7 ? grain.long : grain.size;
      g.fillRect(x, y, w, h);
    }
  }
  return `url(${cv.toDataURL()})`;
}
