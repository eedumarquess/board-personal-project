import { describe, expect, test } from "vitest";
import {
  addDays,
  addMonths,
  catLines,
  catMove,
  dueInfo,
  fitCamera,
  greeting,
  lastWeek,
  level,
  monthDays,
  mmss,
  parseCats,
  pawDays,
  tidy,
  titleOf,
  toWorld,
  validCamera,
  zoomAt,
} from "./logic";
import type { BoardState, Task } from "./types";

describe("câmera", () => {
  test("zoom mantém parado o ponto sob o cursor", () => {
    const cam = { x: 100, y: 50, z: 1 };
    const before = toWorld(cam, 400, 300);
    const after = toWorld(zoomAt(cam, 1.5, 400, 300), 400, 300);
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
  });

  test("zoom fica entre 0,25 e 2", () => {
    expect(zoomAt({ x: 0, y: 0, z: 1 }, 10, 0, 0).z).toBe(2);
    expect(zoomAt({ x: 0, y: 0, z: 1 }, 0.01, 0, 0).z).toBe(0.25);
  });

  test("ver tudo cabe na tela", () => {
    const cards = [
      { x: 0, y: 0, w: 400, h: 400 },
      { x: 1600, y: 900, w: 300, h: 300 },
    ];
    const cam = fitCamera(cards, 1000, 700);
    const right = 1900 * cam.z + cam.x;
    const bottom = 1200 * cam.z + cam.y;
    expect(right).toBeLessThanOrEqual(1000);
    expect(bottom).toBeLessThanOrEqual(700);
    expect(fitCamera([], 1000, 700)).toEqual({ x: 0, y: 0, z: 1 });
  });

  test("câmera salva estragada é descartada", () => {
    expect(validCamera({ x: 1, y: 2, z: 1 })).toBe(true);
    expect(validCamera({ x: 1, y: 2, z: 9 })).toBe(false);
    expect(validCamera({ x: "a", y: 2, z: 1 })).toBe(false);
    expect(validCamera(null)).toBe(false);
  });
});

test("alinhar não sobrepõe cards", () => {
  const cards = Array.from({ length: 9 }, (_, i) => ({ id: "c" + i, w: 200 + i * 20, h: 150 + ((i * 37) % 200) }));
  const pos = tidy(cards, 1200);
  const boxes = cards.map((c) => ({ ...c, ...pos.get(c.id)! }));
  for (const a of boxes) {
    expect(a.x + a.w).toBeLessThanOrEqual(1200);
    for (const b of boxes) {
      if (a === b) continue;
      const overlap = a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
      expect(overlap).toBe(false);
    }
  }
});

describe("datas", () => {
  test("a semana do card Hábitos termina hoje, mesmo virando o ano", () => {
    const w = lastWeek("2027-01-02"); // sábado
    expect(w.map((d) => d.letter).join("")).toBe("DSTQQSS");
    expect([w[0].day, w[6].day]).toEqual(["2026-12-27", "2027-01-02"]);
    expect(w[6].label).toBe("sábado, 2 de janeiro");
  });

  test("soma dias atravessando o ano", () => {
    expect(addDays("2026-12-30", 3)).toBe("2027-01-02");
    expect(addDays("2027-03-01", -1)).toBe("2027-02-28");
  });

  test.each([
    ["2026-12-10", "Atrasado há 8 dias", "late"],
    ["2026-12-17", "Venceu ontem", "late"],
    ["2026-12-18", "Vence hoje", "soon"],
    ["2026-12-19", "Vence amanhã", "soon"],
    ["2026-12-21", "Faltam 3 dias", "soon"],
    ["2026-12-30", "Faltam 12 dias", ""],
  ])("prazo %s", (due, label, tone) => {
    const info = dueInfo(due, "2026-12-18");
    expect(info.label).toBe(label);
    expect(info.tone).toBe(tone);
  });

  test("folhinha mostra mês e dia", () => {
    expect(dueInfo("2027-01-05", "2026-12-18")).toMatchObject({ month: "jan", day: 5 });
  });

  test("patinhas dos últimos 14 dias", () => {
    const paws = pawDays("2026-12-18", ["2026-12-18", "2026-12-05", "2026-12-04"]);
    expect(paws).toHaveLength(14);
    expect(paws[13]).toBe(true);
    expect(paws[0]).toBe(true);
    expect(paws.filter(Boolean)).toHaveLength(2);
  });
});

test("saudação pela hora", () => {
  expect(greeting(3, "Ana")).toBe("Boa madrugada, Ana");
  expect(greeting(9, "")).toBe("Bom dia");
  expect(greeting(13, "Ana")).toBe("Boa tarde, Ana");
  expect(greeting(22, "Ana")).toBe("Boa noite, Ana");
});

test("relógio e nível", () => {
  expect(mmss(1500)).toBe("25:00");
  expect(mmss(61)).toBe("01:01");
  expect(level(0)).toEqual({ level: 1, inLevel: 0 });
  expect(level(250)).toEqual({ level: 3, inLevel: 50 });
});

test("post-it com nome padrão não mostra título", () => {
  const types = [{ type: "nota" as const, name: "Post-it" }];
  expect(titleOf({ type: "nota", title: "Post-it" }, types)).toBe("");
  expect(titleOf({ type: "nota", title: "Mercado" }, types)).toBe("Mercado");
  expect(titleOf({ type: "missoes", title: "Missões" }, types)).toBe("Missões");
});

describe("gatos", () => {
  test("lê nomes e cores da configuração", () => {
    expect(parseCats("Tom:#112233, Jerry:#aabbcc")).toEqual([
      { name: "Tom", coat: "#112233" },
      { name: "Jerry", coat: "#aabbcc" },
    ]);
  });

  test("configuração vazia ou ruim usa os padrões", () => {
    expect(parseCats(undefined)).toHaveLength(2);
    expect(parseCats("Tom:azul")).toEqual(parseCats(""));
  });

  test("o sorteio escolhe o que o gato faz", () => {
    expect([0, 0.4, 0.6, 0.75, 0.99].map((r) => catMove(r))).toEqual(["pular", "andar", "lamber", "visitar", "dormir"]);
  });

  test("de noite o gato dorme mais", () => {
    expect([catMove(0.3, true), catMove(0.5, true)]).toEqual(["dormir", "pular"]);
  });

  test("falas olham o quadro", () => {
    const task = (due: string | null): Task => ({ id: "t", title: "x", due, status: "aberta", doneAt: null, version: 1 });
    const s = {
      today: "2026-12-18",
      tasks: [task(null), task(null), task("2026-12-01")],
      english: { days: [], streak: 0, doneToday: false },
      studied: { days: [], streak: 3, doneToday: true },
    } as unknown as BoardState;
    const lines = catLines("Tom", s, 0);
    expect(lines[0]).toContain("Faltam 2 missões");
    expect(lines[1]).toContain("1 prazo atrasado");
    expect(lines[2]).toBe("E o inglês de hoje?");
    expect(lines[3]).toContain("3 dias de estudo");
  });
});

test("dias do mês do diário", () => {
  expect(addMonths("2026-12", 1)).toBe("2027-01");
  expect(addMonths("2026-01", -1)).toBe("2025-12");
  const feb = monthDays("2028-02");
  expect([feb.length, feb[0], feb.at(-1)]).toEqual([29, "2028-02-01", "2028-02-29"]);
});
