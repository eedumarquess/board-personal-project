import { describe, expect, test } from "vitest";
import { PALETTES } from "./palettes";
import { dotColor, newCardColor, themeOf, THEMES } from "./themes";

// os tipos de card que a API conhece
const types = Object.keys(import.meta.glob("../../api/internal/board/cards/*.json")).map((p) => p.slice(p.lastIndexOf("/") + 1, -5));

describe("estilos de página", () => {
  test("a cortiça continua sendo o padrão", () => {
    expect(THEMES.map((t) => t.id)).toEqual(["cortica", "lousa", "linho"]);
    expect(themeOf({}).id).toBe("cortica");
    expect(themeOf({ tema: "sumiu" }).id).toBe("cortica");
    expect(themeOf({ tema: "lousa" }).name).toBe("Lousa");
  });

  test.each(THEMES)("$name: cores e textura bem formadas", (t) => {
    expect(t.background).toMatch(/^#[0-9a-f]{6}$/);
    expect(t.frame).toMatch(/^#[0-9a-f]{6}$/);
    expect(t.texture.length).toBeGreaterThan(0);
    for (const g of t.texture) {
      expect(g.count).toBeGreaterThan(0);
      expect(g.colors.length).toBeGreaterThan(0);
      expect([g.size.length, g.long.length]).toEqual([2, 2]);
    }
  });

  test.each(THEMES)("$name: cards novos só em cores da paleta do tema", (t) => {
    const palette = PALETTES.find((p) => p.name === t.palette);
    expect(palette).toBeDefined();
    const hexes = palette!.colors.map(([hex]) => hex);
    for (const [type, color] of Object.entries(t.cards)) {
      expect(types).toContain(type);
      expect(hexes).toContain(color);
    }
  });

  test("tipo sem cor no tema nasce com a cor dele", () => {
    const foto = { type: "foto", color: "#ffffff" } as const;
    expect(newCardColor(themeOf({ tema: "lousa" }), foto)).toBe("#ffffff");
    expect(newCardColor(themeOf({ tema: "lousa" }), { type: "nota", color: "#fff3a3" })).toBe("#fff04d");
  });

  test("os pontos da grade aparecem em qualquer fundo", () => {
    expect(dotColor(themeOf({ tema: "lousa" }).background)).toContain("255");
    expect(dotColor(themeOf({}).background)).toContain("27,18,38");
  });
});
