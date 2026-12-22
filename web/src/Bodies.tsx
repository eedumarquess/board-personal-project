import { type FormEvent, useEffect, useRef, useState } from "react";
import { photoUrl } from "./api";
import { addDays, dueInfo, mmss, pawDays } from "./logic";
import type { AgentRequest, BoardState, Card } from "./types";
import type { BoardActions } from "./useBoard";

export interface BodyProps {
  card: Card;
  state: BoardState;
  actions: BoardActions;
}

// ---------------------------------------------------------------- peças comuns

function Check(props: { id: string; text: string; done: boolean; onToggle: (done: boolean) => void; onDelete?: () => void }) {
  const [stamp, setStamp] = useState(false);
  return (
    <div className={`chk ${props.done ? "done" : ""}`}>
      <input
        type="checkbox"
        id={props.id}
        className={stamp ? "stamp" : ""}
        checked={props.done}
        onChange={(e) => {
          setStamp(e.target.checked);
          props.onToggle(e.target.checked);
        }}
        onAnimationEnd={() => setStamp(false)}
      />
      <label htmlFor={props.id}>{props.text}</label>
      {props.onDelete && (
        <button className="x" onClick={props.onDelete} aria-label="Apagar item">
          ✕
        </button>
      )}
    </div>
  );
}

function AddForm(props: { placeholder: string; withDate?: string; onAdd: (text: string, date?: string) => void }) {
  const [text, setText] = useState("");
  const [date, setDate] = useState(props.withDate ?? "");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const t = text.trim();
    if (!t) return;
    props.onAdd(t, props.withDate ? date || props.withDate : undefined);
    setText("");
  };
  return (
    <form className="add" onSubmit={submit}>
      <input value={text} onChange={(e) => setText(e.target.value)} placeholder={props.placeholder} maxLength={200} autoComplete="off" aria-label={props.placeholder} />
      {props.withDate !== undefined && <input type="date" value={date} onChange={(e) => setDate(e.target.value)} aria-label="Prazo" />}
      <button aria-label="Adicionar">+</button>
    </form>
  );
}

/** Texto salvo sozinho depois de uma pausa na digitação e ao sair do campo. */
function useAutosave(value: string, save: (v: string, before: string) => void, delay = 900) {
  const [text, setText] = useState(value);
  const saved = useRef(value);
  const editing = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    if (!editing.current && value !== saved.current) {
      saved.current = value;
      setText(value);
    }
  }, [value]);

  const flush = (v: string) => {
    clearTimeout(timer.current);
    if (v === saved.current) return;
    const before = saved.current;
    saved.current = v;
    save(v, before);
  };
  useEffect(() => () => clearTimeout(timer.current), []);

  return {
    value: text,
    onFocus: () => (editing.current = true),
    onChange: (v: string) => {
      setText(v);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => flush(v), delay);
    },
    onBlur: () => {
      editing.current = false;
      flush(text);
    },
  };
}

const str = (v: unknown, fallback = "") => (typeof v === "string" ? v : fallback);

// ---------------------------------------------------------------- cards

function Missoes({ card, state, actions }: BodyProps) {
  const tasks = state.tasks.filter((t) => !t.due && t.status !== "descartada");
  return (
    <>
      <AddForm placeholder="Nova missão" onAdd={(t) => void actions.addTask(t, undefined, card.id)} />
      {tasks.length ? (
        tasks.map((t) => (
          <Check
            key={t.id}
            id={`${card.id}-${t.id}`}
            text={t.title}
            done={t.status === "feita"}
            onToggle={(done) => void actions.task(t.id, done ? "concluir" : "reabrir", card.id)}
            onDelete={() => void actions.task(t.id, "descartar", card.id)}
          />
        ))
      ) : (
        <p className="empty">Nenhuma missão aberta. Escreva a próxima acima.</p>
      )}
    </>
  );
}

function Prazos({ card, state, actions }: BodyProps) {
  const tasks = state.tasks
    .filter((t): t is typeof t & { due: string } => !!t.due && t.status === "aberta")
    .sort((a, b) => a.due.localeCompare(b.due));
  return (
    <>
      <AddForm placeholder="Novo prazo" withDate={addDays(state.today, 1)} onAdd={(t, d) => void actions.addTask(t, d, card.id)} />
      {tasks.length ? (
        tasks.map((t) => {
          const d = dueInfo(t.due, state.today);
          return (
            <div key={t.id} className={`due ${d.tone}`}>
              <span className="leaf">
                <i>{d.month}</i>
                <b>{d.day}</b>
              </span>
              <span>
                {t.title}
                <small>{d.label}</small>
              </span>
              <button className="x ok" onClick={() => void actions.task(t.id, "concluir", card.id)} aria-label="Concluir prazo" title="Feito">
                ✓
              </button>
              <button className="x" onClick={() => void actions.task(t.id, "descartar", card.id)} aria-label="Apagar prazo" title="Apagar">
                ✕
              </button>
            </div>
          );
        })
      ) : (
        <p className="empty">Nada com data marcada.</p>
      )}
    </>
  );
}

function Nota({ card, actions }: BodyProps) {
  const field = useAutosave(str(card.content.text), (text, before) =>
    void actions.setContent(card.id, { ...card.content, text }, { ...card.content, text: before }, "editar post-it"),
  );
  return (
    <textarea
      className="note"
      value={field.value}
      maxLength={4000}
      placeholder="escreve aqui…"
      aria-label="Texto do post-it"
      onFocus={field.onFocus}
      onChange={(e) => field.onChange(e.target.value)}
      onBlur={field.onBlur}
    />
  );
}

function Foto({ card, state, actions }: BodyProps) {
  const idx = Math.max(0, Math.floor(Number(card.content.photo) || 0));
  const caption = useAutosave(str(card.content.caption), (c, before) =>
    void actions.setContent(card.id, { ...card.content, caption: c }, { ...card.content, caption: before }, "editar legenda"),
  );
  const photos = state.photos;
  return (
    <>
      {photos.length ? (
        <img
          src={photoUrl(photos[idx % photos.length])}
          alt="Foto do mural"
          draggable={false}
          title="clique para trocar"
          onClick={() => void actions.setContent(card.id, { ...card.content, photo: (idx + 1) % photos.length }, card.content, "trocar foto")}
        />
      ) : (
        <div className="nophoto">Sem fotos ainda. Coloque imagens na pasta de fotos do quadro.</div>
      )}
      <input
        value={caption.value}
        maxLength={80}
        aria-label="Legenda"
        placeholder="legenda"
        onFocus={caption.onFocus}
        onChange={(e) => caption.onChange(e.target.value)}
        onBlur={caption.onBlur}
        onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
      />
    </>
  );
}

const studyTime = (m: number) => (m < 60 ? `${m} min` : `${Math.floor(m / 60)}h${m % 60 ? String(m % 60).padStart(2, "0") : ""}`);

function Estudo({ card, state, actions }: BodyProps) {
  const s = state.study;
  const streak = state.studied.streak;
  const sync = state.studySync;
  if (!s) return <p className="empty">Nenhum dia de estudo pela frente. Configure o plano (BOARD_ESTUDO_REPO ou BOARD_ESTUDO_DIR).</p>;
  const deliverables = s.items.filter((it) => !it.kind);
  const reading = s.items.find((it) => it.kind === "leitura");
  return (
    <>
      {streak > 0 && (
        <div className="streak" title="Dias seguidos com algum entregável marcado">
          {streak} {streak === 1 ? "dia seguido" : "dias seguidos"} de estudo
        </div>
      )}
      {state.studyMinutes > 0 && (
        <div className="streak" title="Sessões de estudo registradas hoje pelo Claude Code">
          {studyTime(state.studyMinutes)} de sessão hoje
        </div>
      )}
      <div className="sec">{s.isToday ? "Hoje" : "Próximo dia"}</div>
      <div>{s.title}</div>
      {s.objective && (
        <>
          <div className="sec">Objetivo</div>
          <div>{s.objective}</div>
        </>
      )}
      {deliverables.length > 0 && <div className="sec">Entregáveis</div>}
      {deliverables.map((it, i) => (
        <Check
          key={it.text}
          id={`${card.id}-${s.week}-${i}`}
          text={it.text}
          done={it.done}
          onToggle={(done) => void actions.study(s.week, s.date, it.text, done, card.id)}
        />
      ))}
      {reading && (
        <>
          <div className="sec">Leitura</div>
          <Check
            id={`${card.id}-${s.week}-leitura`}
            text={s.reading}
            done={reading.done}
            onToggle={(done) => void actions.study(s.week, s.date, reading.text, done, card.id)}
          />
        </>
      )}
      {s.english && (
        <>
          <div className="sec">Inglês</div>
          {/* a marca é o carimbo do card Inglês; num dia que ainda não chegou não há o que carimbar */}
          {s.isToday ? (
            <Check
              id={`${card.id}-${s.week}-ingles`}
              text={s.english}
              done={state.english.days.includes(s.date)}
              onToggle={(done) => void actions.english(s.date, done, card.id)}
            />
          ) : (
            <div>{s.english}</div>
          )}
        </>
      )}
      {sync.enabled && (sync.pending > 0 || sync.errors > 0) && (
        <p className="sync" role="status">
          {sync.pending > 0 && `${sync.pending} ${sync.pending === 1 ? "marcação esperando" : "marcações esperando"} para ir ao plano no GitHub. `}
          {sync.errors > 0 && `${sync.errors} não ${sync.errors === 1 ? "achou o item" : "acharam o item"} no arquivo (ele foi editado); vale o arquivo.`}
        </p>
      )}
    </>
  );
}

function Ingles({ card, state, actions }: BodyProps) {
  const e = state.english;
  return (
    <>
      <div className="big">
        {e.streak}
        <small>{e.streak === 1 ? "dia seguido" : "dias seguidos"}</small>
      </div>
      <div className="paws">
        {pawDays(state.today, e.days).map((on, i) => (
          <i key={i} className={`${on ? "on" : ""} ${i === 13 ? "today" : ""}`} style={{ "--a": `${((i * 37) % 31) - 15}deg` } as React.CSSProperties} />
        ))}
      </div>
      <div className="center">
        {e.doneToday ? (
          <button onClick={() => void actions.english(state.today, false, card.id)} title="Tirar o carimbo de hoje">
            Inglês de hoje carimbado
          </button>
        ) : (
          <button className="go" onClick={() => void actions.english(state.today, true, card.id)}>
            Carimbar hoje, +20 XP
          </button>
        )}
      </div>
    </>
  );
}

interface Timer {
  end: number | null; // quando termina, em ms; null = parado
  left: number; // segundos restantes quando parado
}

function Foco({ card, actions }: BodyProps) {
  const minutes = [15, 25, 50].includes(Number(card.content.minutes)) ? Number(card.content.minutes) : 25;
  const key = `board-foco-${card.id}`;
  const [timer, setTimer] = useState<Timer>(() => {
    try {
      const t = JSON.parse(localStorage.getItem(key) ?? "null") as Timer | null;
      if (t && typeof t.left === "number") return t;
    } catch {
      /* relógio salvo estragado: começa do zero */
    }
    return { end: null, left: minutes * 60 };
  });
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(timer));
    } catch {
      /* sem localStorage: o relógio só não sobrevive ao recarregar */
    }
  }, [key, timer]);

  const left = timer.end ? Math.max(0, Math.round((timer.end - now) / 1000)) : timer.left;

  useEffect(() => {
    if (!timer.end) return;
    const id = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(id);
  }, [timer.end]);

  useEffect(() => {
    if (timer.end && left === 0) {
      setTimer({ end: null, left: minutes * 60 });
      void actions.focusDone(minutes, card.id);
    }
  }, [timer.end, left, minutes, actions, card.id]);

  const reset = (m = minutes) => setTimer({ end: null, left: m * 60 });
  const running = timer.end !== null;
  const paused = !running && left < minutes * 60;
  const status = timer.end
    ? `focando até ${new Date(timer.end).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" })}`
    : paused
      ? "pausado"
      : `pronto · +${minutes} XP`;

  return (
    <div className={`foco ${running ? "rodando" : ""}`}>
      <div className="foco-visor">
        <div className="foco-tempo" role="timer">
          {mmss(left)}
        </div>
        <div className="foco-estado">{status}</div>
        <div className="foco-barra" aria-hidden="true">
          <i style={{ width: `${(left / (minutes * 60)) * 100}%` }} />
        </div>
      </div>
      <div className="foco-acoes">
        <button
          className={running ? "on" : "go"}
          onClick={() => {
            setNow(Date.now());
            setTimer(timer.end ? { end: null, left } : { end: Date.now() + left * 1000, left });
          }}
        >
          {running ? "Pausar" : paused ? "Continuar" : "Começar"}
        </button>
        <button onClick={() => reset()} disabled={!running && !paused}>
          Reiniciar
        </button>
      </div>
      <div className="foco-tempos" role="group" aria-label="Duração do foco">
        {[15, 25, 50].map((m) => (
          <button
            key={m}
            className={minutes === m ? "on" : ""}
            aria-pressed={minutes === m}
            disabled={running}
            title={running ? "Pause para trocar a duração" : undefined}
            onClick={() => {
              if (m === minutes) return;
              reset(m);
              void actions.setContent(card.id, { ...card.content, minutes: m }, card.content, "tempo do foco");
            }}
          >
            {m} min
          </button>
        ))}
      </div>
    </div>
  );
}

const actorClass = (actor: string) => (/^[a-z]+$/.test(actor) ? actor : "");

function requestText(r: AgentRequest) {
  const what =
    r.kind === "descartar"
      ? `quer descartar “${r.taskTitle}”`
      : r.due
        ? `quer mudar o prazo de “${r.taskTitle}” para ${r.due.slice(8, 10)}/${r.due.slice(5, 7)}`
        : `quer tirar o prazo de “${r.taskTitle}”`;
  return r.reason ? `${what}: ${r.reason}` : what;
}

function Agentes({ state, actions }: BodyProps) {
  const requests = state.requests ?? [];
  if (!state.activity.length && !requests.length)
    return <p className="empty">Nada por aqui ainda. O que você e os agentes fizerem aparece aqui.</p>;
  return (
    <>
      {requests.length > 0 && <div className="sec">Esperando você</div>}
      {requests.map((r) => (
        <div key={r.id} className={`dialog pedido ${actorClass(r.actor)}`}>
          <span className="face">{r.actor.slice(0, 1).toUpperCase()}</span>
          <p>
            <b>{r.actor}</b>
            {requestText(r)}
          </p>
          <div className="pedido-acoes">
            <button type="button" className="go" onClick={() => void actions.decide(r.id, true)}>
              Aprovar
            </button>
            <button type="button" onClick={() => void actions.decide(r.id, false)}>
              Negar
            </button>
          </div>
        </div>
      ))}
      {requests.length > 0 && state.activity.length > 0 && <div className="sec">Atividade</div>}
      {state.activity.map((a, i) => (
        <div key={a.id || `${a.at}-${i}`} className={`dialog ${actorClass(a.actor)}`}>
          <span className="face">{a.actor.slice(0, 1).toUpperCase()}</span>
          <p>
            <b>{a.actor}</b>
            {a.text}
          </p>
          {a.undoable && (
            <button
              type="button"
              className="desfazer"
              title="Desfazer o que o agente fez"
              onClick={() => void actions.undoAgent(a.id)}
            >
              Desfazer
            </button>
          )}
        </div>
      ))}
    </>
  );
}

export const BODIES: Record<Card["type"], (p: BodyProps) => React.ReactNode> = {
  missoes: Missoes,
  prazos: Prazos,
  nota: Nota,
  foto: Foto,
  estudo: Estudo,
  ingles: Ingles,
  foco: Foco,
  agentes: Agentes,
};
