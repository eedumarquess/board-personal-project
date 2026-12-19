import { expect, test } from "vitest";
import { ApiError, makeApi } from "./api";

function fake(status: number, body: string) {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetcher = (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return new Response(status === 204 ? null : body, { status });
  }) as unknown as typeof fetch;
  return { api: makeApi(fetcher), calls };
}

test("POST sempre leva JSON, mesmo sem corpo", async () => {
  const { api, calls } = fake(204, "");
  await api.lock(true);
  const headers = calls[0].init.headers as Record<string, string>;
  expect(headers["Content-Type"]).toBe("application/json");
  expect(calls[0].init.body).toBe('{"locked":true}');
});

test("criar manda chave de idempotência", async () => {
  const { api, calls } = fake(201, '{"id":"t1"}');
  expect(await api.createTask("Pagar boleto")).toEqual({ id: "t1" });
  const headers = calls[0].init.headers as Record<string, string>;
  expect(headers["Idempotency-Key"]).toMatch(/^[0-9a-f-]{36}$/);
});

test("ids vão escapados na URL", async () => {
  const { api, calls } = fake(200, "{}");
  await api.card("a/b", "elevar", { version: 1 });
  expect(calls[0].url).toBe("/api/cards/a%2Fb/elevar");
});

test("conflito traz o estado atual", async () => {
  const { api } = fake(409, '{"erro":"conflito de versão","atual":{"id":"c1","version":3}}');
  const err = await api.card("c1", "mover", { version: 1 }).catch((e: unknown) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect((err as ApiError).status).toBe(409);
  expect((err as ApiError).atual).toEqual({ id: "c1", version: 3 });
});

test("sem rede vira ApiError com status 0", async () => {
  const api = makeApi((async () => {
    throw new TypeError("fetch failed");
  }) as unknown as typeof fetch);
  const err = await api.state().catch((e: unknown) => e);
  expect((err as ApiError).status).toBe(0);
});

test("erro sem corpo JSON usa o status", async () => {
  const { api } = fake(500, "boom");
  await expect(api.state()).rejects.toThrow("Erro 500");
});

test("decidir pedido e desfazer ação de agente vão para as rotas certas", async () => {
  const { api, calls } = fake(200, '{"id":"p1","status":"aprovado"}');
  expect(await api.decide("p1", "aprovar")).toMatchObject({ status: "aprovado" });
  expect(calls[0].url).toBe("/api/pedidos/p1/aprovar");
  const undo = fake(204, "");
  await undo.api.undoActivity("01ABC");
  expect(undo.calls[0].url).toBe("/api/atividade/01ABC/desfazer");
  expect(undo.calls[0].init.method).toBe("POST");
});
