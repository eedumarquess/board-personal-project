import { expect, test } from "vitest";
import { BOOK_H, BOOK_W, bookGrid, eyeGrid, mix, shadowGrid } from "./book";

test("o caderno cabe na grade, leva a cor da capa e o olho cai dentro dele", () => {
  const book = bookGrid("#8a3346");
  expect([book[0].length, book.length]).toEqual([BOOK_W, BOOK_H]);
  expect(book.flat()).toContain("#8a3346");
  const eye = eyeGrid();
  expect(eye.flat().filter(Boolean).length).toBeGreaterThan(50);
  eye.forEach((row, y) => row.forEach((c, x) => c && expect(book[y][x]).toBeTruthy()));
});

test("a sombra passa do caderno para a direita e para baixo", () => {
  const s = shadowGrid();
  expect(Math.max(...s.map((r) => r.findLastIndex(Boolean)))).toBeGreaterThan(BOOK_W);
  expect(s.findLastIndex((r) => r.some(Boolean))).toBeGreaterThan(BOOK_H);
});

test("mistura de cores", () => {
  expect(mix("#000000", "#ffffff", 0.5)).toBe("#808080");
});
