// As paletas de cor dos cards e o contraste do texto sobre elas.
import { mix } from "./book";

export const INK = "#1b1226"; // o --ink do styles.css

export interface Palette {
  name: string;
  colors: [hex: string, name: string][];
}

/** Cores de card. Todas claras o bastante para o texto escuro. */
export const PALETTES: Palette[] = [
  {
    name: "Clássica",
    colors: [
      ["#f4e9d0", "Papel"],
      ["#fff3a3", "Amarelo"],
      ["#cfe8ff", "Azul-claro"],
      ["#ffd6de", "Rosa-claro"],
      ["#d4f4cf", "Verde-claro"],
      ["#e6dcff", "Lilás"],
      ["#ffffff", "Branco"],
      ["#ffd166", "Ouro"],
      ["#ffb87a", "Laranja"],
      ["#ff9f8f", "Coral"],
      ["#f7a1c4", "Rosa"],
      ["#c3a6f5", "Violeta"],
      ["#8fb8f5", "Azul"],
      ["#86d3ec", "Céu"],
      ["#5fc4b4", "Turquesa"],
      ["#a9d86e", "Limão"],
      ["#d9b48a", "Papelão"],
      ["#c3c7d1", "Cinza"],
    ],
  },
  {
    name: "Quintal",
    colors: [
      ["#f0e4c9", "Areia"],
      ["#ead59c", "Palha"],
      ["#e5b658", "Mostarda"],
      ["#e6a673", "Barro"],
      ["#e29480", "Telha"],
      ["#e3b3a4", "Argila"],
      ["#d2c2ac", "Linho"],
      ["#c2c487", "Oliva"],
      ["#a8c088", "Folha"],
      ["#a4c7ae", "Sálvia"],
      ["#a5c3c4", "Chuva"],
      ["#c7b0c5", "Lavanda"],
    ],
  },
  {
    name: "Fliperama",
    colors: [
      ["#fff04d", "Raio"],
      ["#ffc22e", "Moeda"],
      ["#ff9f55", "Tangerina"],
      ["#ff8a80", "Melancia"],
      ["#ff8dbe", "Chiclete"],
      ["#f59af1", "Neon"],
      ["#bfa6ff", "Uva"],
      ["#96b1ff", "Pixel"],
      ["#4fc8ff", "Piscina"],
      ["#3fe0d0", "Menta"],
      ["#5fe08a", "Sapo"],
      ["#c2f04a", "Ácido"],
    ],
  },
];

/** A paleta de onde a cor saiu; cor que não está em nenhuma cai na primeira. */
export const paletteOf = (color: string): Palette => PALETTES.find((p) => p.colors.some(([hex]) => hex === color)) ?? PALETTES[0];

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const v = parseInt(hex.slice(i, i + 2), 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** Contraste do WCAG entre duas cores, de 1 a 21. */
export function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** Escurece a cor do texto só o quanto precisar para dar leitura (4,5:1) sobre o fundo. */
export function legible(text: string, background: string): string {
  for (let k = 0; k < 1; k += 0.05) {
    const c = mix(text, INK, k);
    if (contrast(c, background) >= 4.5) return c;
  }
  return INK;
}
