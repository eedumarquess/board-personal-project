import { type CSSProperties, useCallback, useEffect, useReducer, useRef, useState } from "react";
import type { Api } from "./api";
import { mix } from "./book";
import { PageWriter, previewOf } from "./diary";
import { DeleteNotebook, NotebookForm } from "./Estante";
import { addDays, addMonths, formatDay, monthDays } from "./logic";
import type { Notebook, PageDay } from "./types";

const MAX = 20000; // o mesmo limite da API

const statusText = (w: PageWriter) =>
  ({
    salvo: w.text ? "Salvo" : "",
    escrevendo: "Escrevendo...",
    salvando: "Salvando...",
    erro: `Ainda não salvou: ${w.error} Tentando de novo.`,
  })[w.status];

interface Props {
  api: Api;
  notebook: Notebook;
  today: string;
  onEdit(name: string, color: string): void;
  /** Tira o caderno do cabeçalho, com as páginas guardadas. */
  onStore(): void;
  /** Apaga o caderno e as páginas, sem volta. */
  onDelete(): void;
  onClose(): void;
}

/** O caderno aberto: índice à esquerda, a página do dia à direita. */
export function Diary({ api, notebook, today, onEdit, onStore, onDelete, onClose }: Props) {
  const { id } = notebook;
  const [editing, setEditing] = useState(false);
  const [day, setDay] = useState(today);
  const [month, setMonth] = useState(today.slice(0, 7));
  const [days, setDays] = useState<PageDay[]>([]);
  const [writer, setWriter] = useState<PageWriter | null>(null);
  const [failed, setFailed] = useState("");
  const [attempt, retry] = useReducer((n: number) => n + 1, 0);
  const [, redraw] = useReducer((n: number) => n + 1, 0);
  const dialog = useRef<HTMLDialogElement>(null);
  const paper = useRef<HTMLTextAreaElement>(null);
  const wantsFocus = useRef(matchMedia("(hover: hover)").matches); // no celular o teclado só sobe com o toque
  const page = writer?.day === day ? writer : null;

  useEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal();
  }, []);

  useEffect(() => {
    api.pages(id).then(setDays, () => {});
  }, [api, id]);

  // abre a página do dia
  useEffect(() => {
    let gone = false;
    setFailed("");
    api.page(id, day).then(
      (p) => {
        if (gone) return;
        const w: PageWriter = new PageWriter(p, (d, version, text) => api.savePage(id, d, version, text), () => {
          redraw();
          if (w.status !== "salvo") return;
          const others = (list: PageDay[]) => list.filter((d) => d.day !== w.day);
          const preview = previewOf(w.text);
          setDays((list) => (preview ? [...others(list), { day: w.day, preview }].sort((a, b) => b.day.localeCompare(a.day)) : others(list)));
        });
        setWriter(w);
      },
      (err: unknown) => !gone && setFailed(err instanceof Error ? err.message : "Algo deu errado."),
    );
    return () => {
      gone = true;
    };
  }, [api, id, day, attempt]);

  useEffect(() => {
    const el = paper.current;
    if (!page || !el || !wantsFocus.current) return;
    wantsFocus.current = false;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
    el.scrollTop = el.scrollHeight;
  }, [page]);

  // sair da aba grava; voltar busca o que foi escrito em outro lugar
  useEffect(() => {
    if (!page) return;
    const onHide = () => void (document.hidden && page.flush());
    const onFocus = () => void api.page(id, page.day).then((p) => page.sync(p), () => {});
    const onLeave = (e: BeforeUnloadEvent) => {
      if (!page.dirty) return;
      void page.flush();
      e.preventDefault();
    };
    document.addEventListener("visibilitychange", onHide);
    window.addEventListener("focus", onFocus);
    window.addEventListener("beforeunload", onLeave);
    return () => {
      document.removeEventListener("visibilitychange", onHide);
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("beforeunload", onLeave);
    };
  }, [api, id, page]);

  /** Vira a página, depois de gravar a atual. Se não gravou, fica nela, com o aviso embaixo. */
  const go = useCallback(
    async (to: string, write = false) => {
      if (page && !(await page.flush())) return;
      wantsFocus.current = write && matchMedia("(hover: hover)").matches;
      setDay(to);
      setMonth(to.slice(0, 7));
    },
    [page],
  );

  const close = async (then?: () => void) => {
    if (page && !(await page.flush())) return;
    const el = dialog.current;
    if (!el?.open) return;
    el.classList.add("fechando");
    await Promise.allSettled(el.getAnimations().map((a) => a.finished));
    el.close();
    then?.();
  };

  const written = new Set(days.map((d) => d.day));
  const isToday = day === today;

  return (
    <dialog
      ref={dialog}
      className="diario"
      aria-label={`Caderno ${notebook.name}`}
      style={{ "--capa": notebook.color, "--capa-escura": mix(notebook.color, "#1b1226", 0.35) } as CSSProperties}
      onCancel={(e) => {
        e.preventDefault();
        void close();
      }}
      onClose={onClose}
      onPointerDown={(e) => e.target === e.currentTarget && void close()}
    >
      <div className="livro">
        <section className="folha indice">
          <div className="titulo">
            <h2>{notebook.name}</h2>
            <button aria-label="Nome e cor do caderno" aria-expanded={editing} onClick={() => setEditing(!editing)}>
              ⋯
            </button>
          </div>
          {editing && (
            <div className="caderno-editar">
              <NotebookForm
                name={notebook.name}
                color={notebook.color}
                action="Salvar"
                onSave={(name, color) => {
                  setEditing(false);
                  onEdit(name, color);
                }}
              />
              <button onClick={() => void close(onStore)}>Guardar caderno</button>
              <DeleteNotebook name={notebook.name} pages={days.length} onDelete={() => void close(onDelete)} />
            </div>
          )}
          <div className="diario-nav">
            <button aria-label="Mês anterior" onClick={() => setMonth(addMonths(month, -1))}>
              ‹
            </button>
            <span aria-live="polite">{formatDay(`${month}-01`, { month: "long", year: "numeric" })}</span>
            <button aria-label="Próximo mês" disabled={month >= today.slice(0, 7)} onClick={() => setMonth(addMonths(month, 1))}>
              ›
            </button>
          </div>
          <div className="mes">
            {[..."DSTQQSS"].map((l, i) => (
              <i key={i} aria-hidden="true">
                {l}
              </i>
            ))}
            {monthDays(month).map((d, i) => (
              <button
                key={d}
                className={`${written.has(d) ? "escrito" : ""} ${d === today ? "hoje" : ""}`}
                style={i === 0 ? ({ gridColumnStart: new Date(`${d}T00:00:00Z`).getUTCDay() + 1 } as CSSProperties) : undefined}
                disabled={d > today}
                aria-current={d === day ? "date" : undefined}
                aria-label={formatDay(d, { day: "numeric", month: "long" }) + (written.has(d) ? ", com texto" : "")}
                onClick={() => void go(d, true)}
              >
                {Number(d.slice(8))}
              </button>
            ))}
          </div>
          <h3>Últimas páginas</h3>
          {days.length === 0 && <p>O que você escrever aparece aqui.</p>}
          <ul>
            {days.slice(0, 5).map((d) => (
              <li key={d.day}>
                <button onClick={() => void go(d.day, true)}>
                  <b>{formatDay(d.day, { day: "2-digit", month: "2-digit" })}</b>
                  <span>{d.preview}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>

        <section className="folha pagina">
          <header>
            <div className="diario-nav">
              <button aria-label="Dia anterior" onClick={() => void go(addDays(day, -1))}>
                ‹
              </button>
              <h2 aria-live="polite">
                {formatDay(day, { weekday: "long" })}
                <small>{formatDay(day, { day: "numeric", month: "long", year: "numeric" })}</small>
              </h2>
              <button aria-label="Próximo dia" disabled={day >= today} onClick={() => void go(addDays(day, 1))}>
                ›
              </button>
            </div>
            <button className="fechar" aria-label="Fechar o diário" onClick={() => void close()}>
              ✕
            </button>
          </header>
          {failed ? (
            <div className="diario-erro" role="alert">
              <p>Não consegui abrir esta página. {failed}</p>
              <button onClick={retry}>Tentar de novo</button>
            </div>
          ) : (
            <textarea
              key={day}
              ref={paper}
              aria-label={`Texto de ${formatDay(day, { day: "numeric", month: "long" })}`}
              placeholder={page ? (isToday ? "Como foi o seu dia?" : "Nada escrito neste dia.") : ""}
              maxLength={MAX}
              readOnly={!page}
              value={page?.text ?? ""}
              onChange={(e) => page?.write(e.target.value)}
              onBlur={() => void page?.flush()}
            />
          )}
          <footer>
            <span role="status" className={page?.status === "erro" ? "erro" : ""}>
              {page && statusText(page)}
            </span>
            {!isToday && <button onClick={() => void go(today, true)}>Ir para hoje</button>}
          </footer>
        </section>
      </div>
    </dialog>
  );
}
