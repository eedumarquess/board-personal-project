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

const CAT = [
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

export const CatSprite = ({ coat }: { coat: string }) => (
  <Pixels map={CAT} pal={{ k: "#1b1226", a: coat, w: "#fff", e: "#8ccf3f", n: "#ef8fa0", p: "#f4b4bd" }} />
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
