// Pixel art desenhada com <rect>: cada caractere do mapa é um pixel da paleta.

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
  return (
    <svg viewBox={`0 0 ${map[0].length} ${map.length}`} aria-hidden="true">
      {map.flatMap((row, y) =>
        [...row].map((ch, x) => (pal[ch] ? <rect key={`${x}-${y}`} x={x} y={y} width={1.04} height={1.04} fill={pal[ch]} /> : null)),
      )}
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

export const CAT_POSES = {
  sentado: [SIT, SIT_TAIL],
  andando: [WALK_A, WALK_B],
  brincando: [WALK_A, WALK_B],
  dormindo: [SLEEP],
  lambendo: [LICK_A, LICK_B],
  esticando: [STRETCH],
  carinho: [happy(SIT), happy(SIT_TAIL)],
};

export const CatSprite = ({ coat, pose }: { coat: string; pose: keyof typeof CAT_POSES }) => (
  <div className="sprite">
    {CAT_POSES[pose].map((map, i) => (
      <Pixels key={`${pose}-${i}`} map={map} pal={{ k: "#1b1226", a: coat, w: "#fff", e: "#8ccf3f", n: "#ef8fa0", p: "#f4b4bd" }} />
    ))}
  </div>
);

const GEAR = ["...###...", ".#.###.#.", ".#######.", "###...###", "###...###", "###...###", ".#######.", ".#.###.#.", "...###..."];
export const GearIcon = () => <Pixels map={GEAR} pal={{ "#": "#1b1226" }} />;

// caderno fechado, com espiral, etiqueta em branco, elástico e o miolo de folhas aparecendo
const NOTEBOOK = [
  "...kkkkkkkkkkkkkkkkk...",
  "..klllllllllllllrllbk..",
  ".ssdbbbbbbbbbbbbrbbbkk.",
  "..kdbbbbbbbbbbbbrbbbkwk",
  ".ssdbbbbbbbbbbbbrbbbkgk",
  "..kdbkkkkkkkkkkkkbbbkwk",
  ".ssdbkyyyyyyyyyykbbbkgk",
  "..kdbkyyyyyyyyyykbbbkwk",
  ".ssdbkyyyyyyyyyykbbbkgk",
  "..kdbkyyyyyyyyyykbbbkwk",
  ".ssdbkyyyyyyyyyykbbbkgk",
  "..kdbkkkkkkkkkkkkbbbkwk",
  ".ssdbbbbbbbbbbbbrbbbkgk",
  "..kdbbbbbbbbbbbbrbbbkwk",
  ".ssdbbbbbbbbbbbbrbbbkgk",
  "..kdbbbbbbbbbbbbrbbbkwk",
  ".ssdbbbbbbbbbbbbrbbbkgk",
  "..kdbbbbbbbbbbbbrbbbkwk",
  ".ssdbbbbbbbbbbbbrbbbkgk",
  "..kddddddddddddddddbkwk",
  "...kkkkkkkkkkkkkkkkkkgk",
  "....kwgwgwgwgwgwgwgwgwk",
  ".....kkkkkkkkkkkkkkkkk.",
];
export const NotebookArt = () => (
  <Pixels map={NOTEBOOK} pal={{ k: "#1b1226", b: "#33658a", l: "#5b8fb5", d: "#234a68", r: "#c92f45", y: "#f8efd6", w: "#fff", g: "#cfc6ae", s: "#d5d9e2" }} />
);

const PENCIL = ["kkkkk", "kpppk", "kpppk", "ksssk", ...Array.from({ length: 13 }, () => "kaeok"), "kwwwk", "kwwwk", ".kwk.", ".kkk.", "..k.."];
export const PencilArt = () => (
  <Pixels map={PENCIL} pal={{ k: "#1b1226", p: "#ef8fa0", s: "#b9bfca", a: "#ffe08a", e: "#ffd166", o: "#d9a336", w: "#e9c89a" }} />
);

/** Textura de cortiça: grão desenhado uma vez num canvas pequeno e repetido. */
export function corkTexture(): string {
  const cv = document.createElement("canvas");
  cv.width = cv.height = 128;
  const g = cv.getContext("2d");
  if (!g) return "";
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  g.fillStyle = "#b9875a";
  g.fillRect(0, 0, 128, 128);
  for (let i = 0; i < 900; i++) {
    g.fillStyle = ["#a8764b", "#c4956a", "#ad7b50", "#94623c", "#d2a87b"][Math.floor(rnd() * (i % 9 ? 3 : 5))];
    g.fillRect(Math.floor(rnd() * 64) * 2, Math.floor(rnd() * 64) * 2, rnd() > 0.7 ? 4 : 2, 2);
  }
  return `url(${cv.toDataURL()})`;
}
