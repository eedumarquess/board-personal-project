import type { AgentRequest, BoardState, Card, NewCard, Notebook, NotebookPage, PageDay, Task } from "./types";

/** Erro devolvido pela API: `atual` vem nos conflitos (409) com a versão que está no servidor. */
export class ApiError extends Error {
  readonly status: number;
  readonly atual?: unknown;

  constructor(status: number, message: string, atual?: unknown) {
    super(message);
    this.status = status;
    this.atual = atual;
  }
}

export type CardAction = "mover" | "redimensionar" | "elevar" | "renomear" | "cor" | "fixar" | "conteudo" | "restaurar" | "apagar";
export type TaskAction = "concluir" | "reabrir" | "descartar" | "restaurar" | "prazo";

export function makeApi(fetcher: typeof fetch = (...a) => fetch(...a)) {
  async function call<T>(method: "GET" | "POST", path: string, body?: unknown, key?: string): Promise<T> {
    const headers: Record<string, string> = {};
    // a API recusa POST sem JSON (proteção contra formulários de outros sites)
    if (method === "POST") headers["Content-Type"] = "application/json";
    if (key) headers["Idempotency-Key"] = key;
    let res: Response;
    try {
      res = await fetcher(path, { method, headers, body: method === "POST" ? JSON.stringify(body ?? {}) : undefined });
    } catch {
      throw new ApiError(0, "Sem conexão com a API.");
    }
    if (res.status === 204) return undefined as T;
    const text = await res.text();
    let data: unknown;
    try {
      data = text ? JSON.parse(text) : undefined;
    } catch {
      data = undefined;
    }
    if (!res.ok) {
      const d = (data ?? {}) as { erro?: string; atual?: unknown };
      throw new ApiError(res.status, d.erro || `Erro ${res.status}`, d.atual);
    }
    return data as T;
  }

  const key = () => crypto.randomUUID();

  return {
    state: () => call<BoardState>("GET", "/api/estado"),
    createCard: (c: NewCard) => call<Card>("POST", "/api/cards", c, key()),
    card: (id: string, acao: CardAction, body: Record<string, unknown>) =>
      call<Card | undefined>("POST", `/api/cards/${encodeURIComponent(id)}/${acao}`, body),
    lock: (locked: boolean) => call<void>("POST", "/api/quadro/travar", { locked }),
    createTask: (title: string, due?: string) => call<Task>("POST", "/api/tarefas", { title, due: due ?? "" }, key()),
    task: (id: string, acao: TaskAction, version: number, due?: string) =>
      call<Task>("POST", `/api/tarefas/${encodeURIComponent(id)}/${acao}`, { version, due: due ?? "" }),
    habit: (name: string, day: string, logged: boolean) =>
      call<void>("POST", `/api/habitos/${encodeURIComponent(name)}`, { day, logged }),
    createHabit: (name: string) => call<{ id: string }>("POST", "/api/habitos", { name }, key()),
    habitAction: (id: string, acao: "arquivar" | "restaurar") =>
      call<void>("POST", `/api/habitos/${encodeURIComponent(id)}/${acao}`, {}),
    study: (week: string, day: string, item: string, checked: boolean) =>
      call<void>("POST", "/api/estudo", { week, day, item, checked }),
    pref: (key: string, value: string) => call<void>("POST", `/api/preferencias/${encodeURIComponent(key)}`, { value }),
    createNotebook: (name: string, color: string) => call<Notebook>("POST", "/api/cadernos", { name, color }),
    editNotebook: (id: string, name: string, color: string) =>
      call<void>("POST", `/api/cadernos/${encodeURIComponent(id)}/editar`, { name, color }),
    notebookAction: (id: string, acao: "guardar" | "restaurar") =>
      call<void>("POST", `/api/cadernos/${encodeURIComponent(id)}/${acao}`, {}),
    deleteNotebook: (id: string, name: string) => call<void>("POST", `/api/cadernos/${encodeURIComponent(id)}/excluir`, { name }),
    pages: (notebook: string) => call<PageDay[]>("GET", `/api/cadernos/${encodeURIComponent(notebook)}/paginas`),
    page: (notebook: string, day: string) =>
      call<NotebookPage>("GET", `/api/cadernos/${encodeURIComponent(notebook)}/paginas/${encodeURIComponent(day)}`),
    savePage: (notebook: string, day: string, version: number, content: string) =>
      call<NotebookPage>("POST", `/api/cadernos/${encodeURIComponent(notebook)}/paginas/${encodeURIComponent(day)}`, { version, content }),
    focus: (minutes: number) => call<void>("POST", "/api/foco", { minutes }),
    decide: (id: string, acao: "aprovar" | "negar") =>
      call<AgentRequest>("POST", `/api/pedidos/${encodeURIComponent(id)}/${acao}`, {}),
    undoActivity: (id: string) => call<void>("POST", `/api/atividade/${encodeURIComponent(id)}/desfazer`, {}),
  };
}

export type Api = ReturnType<typeof makeApi>;

export const photoUrl = (name: string) => `/api/fotos/${encodeURIComponent(name)}`;
