import { expect, test } from "vitest";
import { History, type Step } from "./history";

function counter() {
  const log: string[] = [];
  const step = (name: string): Step => ({
    label: name,
    undo: async () => void log.push("undo " + name),
    redo: async () => void log.push("redo " + name),
  });
  return { log, step };
}

test("desfaz e refaz na ordem certa", async () => {
  const h = new History();
  const { log, step } = counter();
  h.push(step("a"));
  h.push(step("b"));
  await h.undo();
  await h.undo();
  await h.redo();
  expect(log).toEqual(["undo b", "undo a", "redo a"]);
  expect(h.canUndo).toBe(true);
  expect(h.canRedo).toBe(true);
});

test("ação nova apaga o refazer", async () => {
  const h = new History();
  const { step } = counter();
  h.push(step("a"));
  await h.undo();
  h.push(step("b"));
  expect(h.canRedo).toBe(false);
});

test("pilha vazia não faz nada", async () => {
  const h = new History();
  expect(await h.undo()).toBeNull();
  expect(await h.redo()).toBeNull();
});

test("passo que falha sai da pilha", async () => {
  const h = new History();
  h.push({ label: "x", undo: () => Promise.reject(new Error("409")), redo: async () => {} });
  await expect(h.undo()).rejects.toThrow("409");
  expect(h.canUndo).toBe(false);
  expect(h.canRedo).toBe(false);
});

test("guarda no máximo o limite", async () => {
  const h = new History(2);
  const { log, step } = counter();
  h.push(step("a"));
  h.push(step("b"));
  h.push(step("c"));
  await h.undo();
  await h.undo();
  expect(await h.undo()).toBeNull();
  expect(log).toEqual(["undo c", "undo b"]);
});
