import { expect, test } from "vitest";
import { heat, mondayOf, monthly, rate, weekly } from "./evolution";
import { addDays } from "./logic";

const today = "2026-12-22"; // terça
const habit = (id: string, since: string, days: string[]) => ({ id, name: id, since, days });
const run = (from: string, n: number) => Array.from({ length: n }, (_, i) => addDays(from, i));

test("a conta começa no cadastro e hoje só entra depois de marcado", () => {
  const h = habit("a", "2026-12-20", ["2026-12-20"]);
  expect(rate([h], "2026-12-01", today, today)).toEqual({ done: 1, total: 2, pct: 50 });
  expect(rate([{ ...h, days: [...h.days, today] }], "2026-12-01", today, today)).toEqual({ done: 2, total: 3, pct: 67 });
  expect(rate([habit("novo", today, [])], "2026-12-01", today, today)).toBeNull();
  expect(rate([h], "2026-12-01", "2026-12-10", today)).toBeNull();
});

test("a semana vai de segunda a domingo", () => {
  expect(mondayOf("2026-12-21")).toBe("2026-12-21");
  expect(mondayOf("2026-12-27")).toBe("2026-12-21");
  const w = weekly([habit("a", "2026-12-14", run("2026-12-14", 7)), habit("b", "2026-12-18", [])], today);
  expect(w.map((x) => [x.monday, x.done, x.total])).toEqual([
    ["2026-12-14", 7, 10],
    ["2026-12-21", 0, 2],
  ]);
});

test("mapa de calor: níveis, dias sem hábito e dias que não chegaram", () => {
  const cols = heat([habit("a", "2026-12-16", ["2026-12-16", "2026-12-17", today]), habit("b", "2026-12-17", ["2026-12-17"])], today, 2);
  expect(cols.map((c) => c.days.map((d) => d?.level ?? null))).toEqual([
    [null, null, 3, 3, 0, 0, 0],
    [0, 1, null, null, null, null, null],
  ]);
});

test("mês contra mês só compara com histórico suficiente", () => {
  const [velho, novo] = monthly([habit("velho", "2026-10-01", run(addDays(today, -29), 15)), habit("novo", "2026-11-20", [])], today);
  expect(velho.now).toEqual({ done: 15, total: 29, pct: 52 });
  expect(velho.before?.pct).toBe(0);
  expect(novo.before).toBeNull();
});
