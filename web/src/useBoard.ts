import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { type Api, ApiError, type CardAction, type TaskAction } from "./api";
import { History } from "./history";
import { gridStep, snap } from "./logic";
import type { BoardState, Card, NewCard, Task } from "./types";

export interface Notice {
  id: number;
  msg: string;
  undo?: boolean;
}

export interface Spark {
  id: number;
  x: number;
  y: number;
}

type Geometry = Partial<Pick<Card, "x" | "y" | "r" | "w" | "h">>;

const inverseTask: Partial<Record<TaskAction, TaskAction>> = {
  concluir: "reabrir",
  reabrir: "concluir",
  descartar: "restaurar",
  restaurar: "descartar",
};

const taskLabel: Partial<Record<TaskAction, string>> = {
  concluir: "concluir",
  reabrir: "reabrir",
  descartar: "apagar item",
  restaurar: "restaurar item",
};

/**
 * Estado do quadro vindo da API. Todo comando passa por uma fila: assim cada um lê a versão
 * que o anterior deixou e não há conflito entre os próprios cliques.
 */
export function useBoard(api: Api) {
  const [state, setState] = useState<BoardState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [sparks, setSparks] = useState<Spark[]>([]);
  const [popId, setPopId] = useState<string | null>(null);
  const [hist, setHist] = useState({ canUndo: false, canRedo: false });

  const ref = useRef<BoardState | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const history = useRef(new History());
  const versions = useRef(new Map<string, number>()); // cards apagados e tarefas fora da lista

  const update = useCallback((f: (s: BoardState) => BoardState) => {
    if (!ref.current) return;
    ref.current = f(ref.current);
    setState(ref.current);
  }, []);

  const notify = useCallback((msg: string, undo = false) => setNotice({ id: Date.now(), msg, undo }), []);
  const syncHist = useCallback(() => setHist({ canUndo: history.current.canUndo, canRedo: history.current.canRedo }), []);

  const enqueue = useCallback(<T,>(fn: () => Promise<T>): Promise<T> => {
    const p = queue.current.then(fn);
    queue.current = p.catch(() => {});
    return p;
  }, []);

  /** Busca o estado; devolve quanto de EXP mudou desde o último. */
  const refresh = useCallback(async () => {
    const before = ref.current?.xp;
    const s = await api.state();
    ref.current = s;
    setState(s);
    setLoadError(null);
    return before === undefined ? 0 : s.xp - before;
  }, [api]);

  const patchCard = useCallback(
    (c: Card) =>
      update((s) => ({
        ...s,
        cards: s.cards.some((x) => x.id === c.id) ? s.cards.map((x) => (x.id === c.id ? c : x)) : [...s.cards, c],
      })),
    [update],
  );

  const handle = useCallback(
    async (err: unknown) => {
      if (err instanceof ApiError && err.status === 409) {
        notify("Isso mudou em outro lugar. Atualizei o quadro.");
      } else {
        notify(err instanceof Error ? err.message : "Algo deu errado.");
      }
      await refresh().catch(() => {});
    },
    [notify, refresh],
  );

  const celebrate = useCallback(
    (delta: number, at?: string) => {
      const s = ref.current;
      if (delta <= 0 || !s) return;
      const before = Math.floor((s.xp - delta) / 100);
      notify(Math.floor(s.xp / 100) > before ? `Subiu para o nível ${Math.floor(s.xp / 100) + 1}` : `+${delta} XP`);
      const c = s.cards.find((x) => x.id === at);
      if (c) {
        const id = Date.now() + Math.random();
        setSparks((list) => [...list, { id, x: c.x + c.w / 2, y: c.y + 30 }]);
        setTimeout(() => setSparks((list) => list.filter((x) => x.id !== id)), 800);
      }
    },
    [notify],
  );

  // ------------------------------------------------------------ comandos de baixo nível (rodam dentro da fila)

  const cardOp = useCallback(
    async (id: string, acao: CardAction, body: Record<string, unknown> = {}) => {
      const cur = ref.current?.cards.find((c) => c.id === id);
      const version = cur?.version ?? versions.current.get(id);
      if (version === undefined) throw new ApiError(404, "Esse card não existe mais.");
      const c = await api.card(id, acao, { ...body, version });
      if (acao === "apagar") {
        versions.current.set(id, version + 1);
        update((s) => ({ ...s, cards: s.cards.filter((x) => x.id !== id) }));
      } else if (c) {
        versions.current.delete(id);
        patchCard(c);
      }
    },
    [api, patchCard, update],
  );

  const taskOp = useCallback(
    async (id: string, acao: TaskAction, due?: string) => {
      const version = ref.current?.tasks.find((t) => t.id === id)?.version ?? versions.current.get(id);
      if (version === undefined) throw new ApiError(404, "Essa tarefa não existe mais.");
      const t = await api.task(id, acao, version, due);
      versions.current.set(id, t.version);
    },
    [api],
  );

  /** Roda um comando, guarda como desfazer e atualiza o estado (EXP, atividade). */
  const run = useCallback(
    (label: string, act: () => Promise<void>, undo?: () => Promise<void>, redo?: () => Promise<void>, at?: string) =>
      enqueue(async () => {
        try {
          await act();
          if (undo) history.current.push({ label, undo, redo: redo ?? act });
        } catch (err) {
          await handle(err);
          return;
        } finally {
          syncHist();
        }
        const delta = await refresh().catch(() => 0);
        celebrate(delta, at);
      }),
    [enqueue, handle, syncHist, refresh, celebrate],
  );

  const travel = useCallback(
    (dir: "undo" | "redo") =>
      enqueue(async () => {
        try {
          const step = await (dir === "undo" ? history.current.undo() : history.current.redo());
          if (step) notify(`${dir === "undo" ? "Desfeito" : "Refeito"}: ${step.label}`);
        } catch (err) {
          await handle(err);
        } finally {
          syncHist();
        }
        await refresh().catch(() => {});
      }),
    [enqueue, handle, notify, syncHist, refresh],
  );

  // ------------------------------------------------------------ carregar e manter em dia

  useEffect(() => {
    const load = () =>
      enqueue(refresh).catch((err: unknown) => setLoadError(err instanceof Error ? err.message : "A API não respondeu."));
    void load();
    const onFocus = () => void load();
    window.addEventListener("focus", onFocus);
    const timer = setInterval(load, 60_000);
    return () => {
      window.removeEventListener("focus", onFocus);
      clearInterval(timer);
    };
  }, [enqueue, refresh]);

  // ------------------------------------------------------------ ações

  const actions = useMemo(() => {
    const card = (id: string) => ref.current?.cards.find((c) => c.id === id);
    const zOf = (id: string) => card(id)?.z ?? 1;

    const geometry = (id: string, g: Geometry) => {
      const c = card(id);
      if (c) patchCard({ ...c, ...g });
    };
    const sendGeometry = (id: string, g: Geometry) =>
      g.w !== undefined ? cardOp(id, "redimensionar", { x: g.x, y: g.y, w: g.w, h: g.h }) : cardOp(id, "mover", { x: g.x, y: g.y, r: g.r, z: zOf(id) });

    const create = (label: string, nc: NewCard) => {
      let id = "";
      return run(
        label,
        async () => {
          const c = await api.createCard(nc);
          id = c.id;
          patchCard(c);
          setPopId(c.id);
        },
        () => cardOp(id, "apagar"),
        () => cardOp(id, "restaurar"),
      );
    };

    return {
      refresh: () => enqueue(refresh),
      /** Estado de tela (câmera, gatos, cronômetro): muda na hora, grava no banco, sem entrar no desfazer. */
      pref(key: string, value: string) {
        update((s) => ({ ...s, prefs: { ...s.prefs, [key]: value } }));
        void api.pref(key, value).catch(() => notify("Não consegui salvar essa configuração."));
      },
      undo: () => travel("undo"),
      redo: () => travel("redo"),

      /** Move ou redimensiona: muda na tela na hora e manda para a API em seguida. */
      setGeometry(id: string, to: Geometry, from: Geometry) {
        geometry(id, to);
        return run(
          to.w !== undefined ? "redimensionar" : "mover",
          () => sendGeometry(id, to),
          () => sendGeometry(id, from),
        );
      },

      arrange(moves: { id: string; to: Geometry; from: Geometry }[]) {
        if (!moves.length) return Promise.resolve();
        for (const m of moves) geometry(m.id, m.to);
        return run(
          "alinhar cards",
          async () => {
            for (const m of moves) await sendGeometry(m.id, m.to);
          },
          async () => {
            for (const m of moves) await sendGeometry(m.id, m.from);
          },
        );
      },

      raise(id: string) {
        const s = ref.current;
        const c = card(id);
        if (!s || !c) return;
        const top = Math.max(0, ...s.cards.map((x) => x.z));
        if (c.z === top && s.cards.filter((x) => x.z === top).length === 1) return;
        patchCard({ ...c, z: top + 1 });
        void enqueue(() => cardOp(id, "elevar")).catch(handle);
      },

      rename(id: string, title: string) {
        const old = card(id)?.title;
        if (!old || old === title) return Promise.resolve();
        return run("renomear", () => cardOp(id, "renomear", { title }), () => cardOp(id, "renomear", { title: old }));
      },

      recolor(id: string, color: string) {
        const old = card(id)?.color;
        if (!old || old === color) return Promise.resolve();
        return run("trocar a cor", () => cardOp(id, "cor", { color }), () => cardOp(id, "cor", { color: old }));
      },

      pin(id: string, pinned: boolean) {
        return run(pinned ? "fixar" : "soltar", () => cardOp(id, "fixar", { pinned }), () => cardOp(id, "fixar", { pinned: !pinned }));
      },

      setContent(id: string, content: Record<string, unknown>, before: Record<string, unknown>, label = "editar card") {
        const c = card(id);
        if (c) patchCard({ ...c, content });
        return run(label, () => cardOp(id, "conteudo", { content }), () => cardOp(id, "conteudo", { content: before }));
      },

      addCard: (nc: NewCard) => create("criar card", nc),

      duplicate(id: string) {
        const c = card(id);
        if (!c) return Promise.resolve();
        const step = gridStep(ref.current?.prefs ?? {});
        return create("duplicar", { type: c.type, x: snap(c.x + 30, step), y: snap(c.y + 30, step), w: c.w, h: c.h, r: c.r, color: c.color, title: c.title, content: c.content });
      },

      remove(id: string) {
        const done = run("apagar card", () => cardOp(id, "apagar"), () => cardOp(id, "restaurar"));
        notify("Card apagado", true);
        return done;
      },

      setLocked(locked: boolean) {
        return run(
          locked ? "travar" : "destravar",
          async () => {
            await api.lock(locked);
            update((s) => ({ ...s, locked }));
          },
          () => api.lock(!locked),
        );
      },

      addTask(title: string, due: string | undefined, at: string) {
        let id = "";
        return run(
          due ? "criar prazo" : "criar missão",
          async () => {
            const t: Task = await api.createTask(title, due);
            id = t.id;
            versions.current.set(id, t.version);
          },
          () => taskOp(id, "descartar"),
          () => taskOp(id, "restaurar"),
          at,
        );
      },

      task(id: string, acao: TaskAction, at: string) {
        const back = inverseTask[acao];
        return run(taskLabel[acao] ?? acao, () => taskOp(id, acao), back ? () => taskOp(id, back) : undefined, undefined, at);
      },

      english(day: string, logged: boolean, at: string) {
        return run(
          logged ? "carimbar inglês" : "tirar carimbo",
          () => api.habit("ingles", day, logged),
          () => api.habit("ingles", day, !logged),
          undefined,
          at,
        );
      },

      addHabit(name: string, at: string) {
        let id = "";
        return run(
          "criar hábito",
          async () => {
            id = (await api.createHabit(name)).id;
          },
          () => api.habitAction(id, "arquivar"),
          () => api.habitAction(id, "restaurar"),
          at,
        );
      },

      /** Marca ou desmarca um dia de um hábito cadastrado. */
      habit(id: string, day: string, logged: boolean, at: string) {
        return run(
          logged ? "marcar hábito" : "desmarcar hábito",
          () => api.habit(id, day, logged),
          () => api.habit(id, day, !logged),
          undefined,
          at,
        );
      },

      /** Tira o hábito da lista; os dias marcados ficam guardados. */
      removeHabit(id: string) {
        return run("tirar hábito", () => api.habitAction(id, "arquivar"), () => api.habitAction(id, "restaurar")).then(() => {
          if (!ref.current?.habits.some((h) => h.id === id)) notify("Hábito fora da lista, histórico guardado", true);
        });
      },

      study(week: string, day: string, item: string, checked: boolean, at: string) {
        return run(
          checked ? "marcar entregável" : "desmarcar entregável",
          () => api.study(week, day, item, checked),
          () => api.study(week, day, item, !checked),
          undefined,
          at,
        );
      },

      addNotebook(name: string, color: string) {
        let id = "";
        return run(
          "criar caderno",
          async () => {
            id = (await api.createNotebook(name, color)).id;
          },
          () => api.notebookAction(id, "guardar"),
          () => api.notebookAction(id, "restaurar"),
        );
      },

      editNotebook(id: string, name: string, color: string) {
        const old = ref.current?.notebooks.find((n) => n.id === id);
        if (!old || (old.name === name && old.color === color)) return Promise.resolve();
        return run("editar caderno", () => api.editNotebook(id, name, color), () => api.editNotebook(id, old.name, old.color));
      },

      /** Tira o caderno do cabeçalho; as páginas ficam, e criar com o mesmo nome traz de volta. */
      storeNotebook(id: string) {
        return run("guardar caderno", () => api.notebookAction(id, "guardar"), () => api.notebookAction(id, "restaurar")).then(() => {
          if (!ref.current?.notebooks.some((n) => n.id === id)) notify("Caderno guardado com as páginas", true);
        });
      },

      /** Apaga o caderno e as páginas. Não entra no desfazer: não tem volta. */
      deleteNotebook(id: string, name: string) {
        return run("excluir caderno", () => api.deleteNotebook(id, name)).then(() => {
          if (!ref.current?.notebooks.some((n) => n.id === id)) notify("Caderno excluído");
        });
      },

      focusDone(minutes: number, at: string) {
        return run("foco", () => api.focus(minutes), undefined, undefined, at);
      },

      /** Aprova ou nega um pedido de agente. Não entra no desfazer local: a decisão fica no log. */
      decide(id: string, approve: boolean) {
        return enqueue(async () => {
          try {
            await api.decide(id, approve ? "aprovar" : "negar");
            notify(approve ? "Pedido aprovado" : "Pedido negado");
          } catch (err) {
            await handle(err);
            return;
          }
          await refresh().catch(() => {});
        });
      },

      /** Desfaz uma ação feita por um agente (bloco Agentes). */
      undoAgent(id: string) {
        return enqueue(async () => {
          try {
            await api.undoActivity(id);
            notify("Ação do agente desfeita");
          } catch (err) {
            await handle(err);
            return;
          }
          await refresh().catch(() => {});
        });
      },
    };
  }, [api, cardOp, enqueue, handle, notify, patchCard, refresh, run, taskOp, travel, update]);

  return { state, loadError, notice, sparks, popId, hist, actions, notify };
}

export type BoardActions = ReturnType<typeof useBoard>["actions"];
