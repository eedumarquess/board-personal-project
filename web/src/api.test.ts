import { expect, test } from "vitest";
import { checkHealth } from "./api";

const responde = (body: string, status: number): typeof fetch =>
  async () => new Response(body, { status });

test("API saudável", async () => {
  expect(await checkHealth(responde('{"status":"ok"}', 200))).toBe("ok");
});

test("erro do servidor", async () => {
  expect(await checkHealth(responde("", 500))).toBe("fora");
});

test("sem rede", async () => {
  const semRede: typeof fetch = async () => {
    throw new TypeError("fetch failed");
  };
  expect(await checkHealth(semRede)).toBe("fora");
});
