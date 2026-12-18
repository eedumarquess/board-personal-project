export type ApiStatus = "ok" | "fora";

export async function checkHealth(fetcher: typeof fetch = fetch): Promise<ApiStatus> {
  try {
    const res = await fetcher("/api/health");
    if (!res.ok) return "fora";
    const body = (await res.json()) as { status?: string };
    return body.status === "ok" ? "ok" : "fora";
  } catch {
    return "fora";
  }
}
