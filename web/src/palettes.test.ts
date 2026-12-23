import { describe, expect, test } from "vitest";
import { BODIES } from "./Bodies";
import { contrast, INK, legible, PALETTES, paletteOf } from "./palettes";

// os mesmos JSONs que a API embute
const cards = import.meta.glob<{ color: string }>("../../api/internal/board/cards/*.json", { eager: true, import: "default" });

const all = PALETTES.flatMap((p) => p.colors);

describe("paletas", () => {
  test("Clássica, Quintal e Fliperama, nesta ordem", () => {
    expect(PALETTES.map((p) => [p.name, p.colors.length])).toEqual([
      ["Clássica", 18],
      ["Quintal", 12],
      ["Fliperama", 12],
    ]);
  });

  test("cada cor é um hex minúsculo (como a API grava) e só aparece uma vez", () => {
    for (const [hex] of all) expect(hex).toMatch(/^#[0-9a-f]{6}$/);
    expect(new Set(all.map(([hex]) => hex)).size).toBe(all.length);
    expect(new Set(all.map(([, name]) => name)).size).toBe(all.length);
  });

  test("o texto escuro é legível em todas", () => {
    for (const [hex, name] of all) expect(contrast(INK, hex), name).toBeGreaterThanOrEqual(7);
  });

  test("cada tipo de card da API tem um desenho na tela", () => {
    const types = Object.keys(cards).map((path) => path.split("/").pop()!.replace(".json", ""));
    expect(types.sort()).toEqual(Object.keys(BODIES).sort());
  });

  test("a cor padrão de cada tipo de card está na Clássica", () => {
    for (const t of Object.values(cards)) expect(PALETTES[0].colors.map(([hex]) => hex)).toContain(t.color);
  });

  test("acha a paleta da cor; cor de fora cai na primeira", () => {
    expect(paletteOf("#e29480").name).toBe("Quintal");
    expect(paletteOf("#4fc8ff").name).toBe("Fliperama");
    expect(paletteOf("#123456").name).toBe("Clássica");
  });
});

describe("contraste", () => {
  test("preto no branco é 21, cor nela mesma é 1", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21);
    expect(contrast("#4fc8ff", "#4fc8ff")).toBe(1);
  });

  test("quem já é legível não muda", () => {
    expect(legible("#c92f45", "#ffffff")).toBe("#c92f45");
  });

  test("vermelho e verde ficam legíveis em qualquer cor de card", () => {
    for (const [hex, name] of all)
      for (const text of ["#c92f45", "#2f7d45"]) expect(contrast(legible(text, hex), hex), `${text} em ${name}`).toBeGreaterThanOrEqual(4.5);
  });
});
