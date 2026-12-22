import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { ApiError } from "./api";
import { joinPages, PageWriter, previewOf } from "./diary";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const page = (content = "", version = 0) => ({ day: "2026-12-22", content, version });

test("grava uma vez quando a escrita para", async () => {
  const save = vi.fn(async (_d: string, v: number, c: string) => page(c, v + 1));
  const w = new PageWriter(page(), save, () => {});
  w.write("D");
  w.write("Dia bom");
  expect(w.status).toBe("escrevendo");
  await vi.advanceTimersByTimeAsync(1000);
  expect(save.mock.calls).toEqual([["2026-12-22", 0, "Dia bom"]]);
  expect(w.status).toBe("salvo");
  w.write("Dia bom!");
  expect(await w.flush()).toBe(true);
  expect(save).toHaveBeenLastCalledWith("2026-12-22", 1, "Dia bom!");
  await vi.advanceTimersByTimeAsync(9000);
  expect(save).toHaveBeenCalledTimes(2);
});

test("o que foi escrito durante a gravação também vai", async () => {
  const save = vi.fn(async (_d: string, v: number, c: string) => {
    if (c === "um") w.write("um dois");
    return page(c, v + 1);
  });
  const w: PageWriter = new PageWriter(page(), save, () => {});
  w.write("um");
  expect(await w.flush()).toBe(true);
  expect(save).toHaveBeenLastCalledWith("2026-12-22", 1, "um dois");
  expect(w.dirty).toBe(false);
});

test("sem API o texto fica na página e a gravação é tentada de novo", async () => {
  const save = vi.fn(async (_d: string, v: number, c: string) => page(c, v + 1));
  save.mockRejectedValueOnce(new ApiError(0, "Sem conexão com a API."));
  const w = new PageWriter(page(), save, () => {});
  w.write("não me perca");
  expect(await w.flush()).toBe(false);
  expect([w.status, w.text, w.error]).toEqual(["erro", "não me perca", "Sem conexão com a API."]);
  await vi.advanceTimersByTimeAsync(5000);
  expect([w.status, w.dirty]).toEqual(["salvo", false]);
});

test("conflito com outra aba junta os dois textos", async () => {
  const save = vi.fn(async (_d: string, v: number, c: string) => page(c, v + 1));
  save.mockRejectedValueOnce(new ApiError(409, "conflito", page("do celular", 3)));
  const w = new PageWriter(page(), save, () => {});
  w.write("do PC");
  expect(await w.flush()).toBe(true);
  expect(w.text).toBe("do celular\n\ndo PC");
  expect(save).toHaveBeenLastCalledWith("2026-12-22", 3, "do celular\n\ndo PC");
});

test("juntar não repete o que já está lá", () => {
  expect(joinPages("oi, tudo", "oi")).toBe("oi, tudo");
  expect(joinPages("oi", "oi, tudo")).toBe("oi, tudo");
});

test("sync só troca página sem nada por gravar", () => {
  const w = new PageWriter(page("a", 1), async () => page(), () => {});
  w.sync(page("b", 2));
  expect(w.text).toBe("b");
  w.write("bc");
  w.sync(page("z", 3));
  expect(w.text).toBe("bc");
  expect(previewOf(" Um\n\ndia  bom ")).toBe("Um dia bom");
});
