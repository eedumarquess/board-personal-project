import { type CSSProperties, useEffect, useMemo, useRef, useState } from "react";
import { makeApi } from "./api";
import { Board, type BoardHandle } from "./Board";
import { COLORS, greeting, level, parseCats, tidy, TYPES } from "./logic";
import { pawUrl } from "./pixels";
import type { CardType } from "./types";
import { useBoard } from "./useBoard";

type Menu = { kind: "add"; rect: DOMRect } | { kind: "card"; id: string; rect: DOMRect } | null;

const NAME = (import.meta.env.VITE_NOME as string | undefined)?.trim() ?? "";
const CATS = parseCats(import.meta.env.VITE_GATOS as string | undefined);
const calm = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

function useStoredFlag(key: string, initial: boolean) {
  const [v, setV] = useState(() => {
    try {
      const s = localStorage.getItem(key);
      return s === null ? initial : s === "1";
    } catch {
      return initial;
    }
  });
  const set = (next: boolean) => {
    setV(next);
    try {
      localStorage.setItem(key, next ? "1" : "0");
    } catch {
      /* sem localStorage */
    }
  };
  return [v, set] as const;
}

export function App() {
  const api = useMemo(() => makeApi(), []);
  const { state, loadError, notice, sparks, popId, hist, actions } = useBoard(api);
  const [menu, setMenu] = useState<Menu>(null);
  const [toastOn, setToastOn] = useState(false);
  const [catsOn, setCatsOn] = useStoredFlag("board-gatos", true);
  const board = useRef<BoardHandle>(null);
  const now = new Date();

  useEffect(() => {
    document.documentElement.style.setProperty("--paw", pawUrl);
  }, []);

  useEffect(() => {
    if (!notice) return;
    setToastOn(true);
    const t = setTimeout(() => setToastOn(false), 3500);
    return () => clearTimeout(t);
  }, [notice]);

  // Ctrl+Z / Ctrl+Y fora dos campos de texto; Esc fecha o menu
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMenu(null);
      if ((e.target as HTMLElement).matches?.("input, textarea") || !(e.ctrlKey || e.metaKey)) return;
      const k = e.key.toLowerCase();
      if (k === "z" && !e.shiftKey) {
        e.preventDefault();
        void actions.undo();
      } else if (k === "y" || k === "z") {
        e.preventDefault();
        void actions.redo();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [actions]);

  if (!state) {
    return (
      <div className="loading">
        <p role="status">{loadError ? `A API não respondeu (${loadError}). Tentando de novo a cada minuto.` : "Abrindo o quadro..."}</p>
      </div>
    );
  }

  const { level: lvl, inLevel } = level(state.xp);
  const card = menu?.kind === "card" ? state.cards.find((c) => c.id === menu.id) : undefined;

  const addCard = (type: CardType) => {
    setMenu(null);
    const center = board.current?.center() ?? { x: 400, y: 300 };
    const t = { missoes: [330, 330], prazos: [340, 340], nota: [220, 190], foto: [230, 300], estudo: [400, 475], ingles: [320, 265], foco: [270, 235], agentes: [340, 310] }[type];
    void actions.addCard({ type, x: Math.round(center.x - t[0] / 2 + Math.random() * 60 - 30), y: Math.round(center.y - t[1] / 2) });
  };

  const arrange = async () => {
    const pos = tidy(state.cards, board.current?.width() ?? 1200);
    const moves = state.cards
      .map((c) => ({ c, p: pos.get(c.id)! }))
      .filter(({ c, p }) => c.x !== p.x || c.y !== p.y || c.r !== 0)
      .map(({ c, p }) => ({ id: c.id, to: { x: p.x, y: p.y, r: 0 }, from: { x: c.x, y: c.y, r: c.r } }));
    await actions.arrange(moves);
    board.current?.fit();
  };

  const menuStyle = (rect: DOMRect): CSSProperties => ({
    left: Math.max(8, Math.min(rect.left, window.innerWidth - 222)),
    top: Math.max(8, Math.min(rect.bottom + 8, window.innerHeight - 340)),
  });

  return (
    <>
      <header id="hud">
        <div>
          <h1>{greeting(now.getHours(), NAME)}</h1>
          <div id="date">{now.toLocaleDateString("pt-BR", { weekday: "long", day: "numeric", month: "long" })}</div>
        </div>
        <div className="xp">
          <b>Nível {lvl}</b>
          <div className="xpbar" role="progressbar" aria-valuenow={inLevel} aria-valuemin={0} aria-valuemax={100} aria-label="EXP do nível">
            <i style={{ width: `${inLevel}%` }} />
          </div>
          <span>{inLevel}/100</span>
        </div>
        <div className="tools">
          <button className="go" onClick={(e) => setMenu({ kind: "add", rect: e.currentTarget.getBoundingClientRect() })}>
            + Card
          </button>
          <button onClick={() => void actions.undo()} disabled={!hist.canUndo} title="Ctrl+Z">
            Desfazer
          </button>
          <button onClick={() => void actions.redo()} disabled={!hist.canRedo} title="Ctrl+Y">
            Refazer
          </button>
          <button onClick={() => void arrange()} disabled={state.locked}>
            Alinhar cards
          </button>
          <button className={state.locked ? "on" : ""} onClick={() => void actions.setLocked(!state.locked)}>
            {state.locked ? "Destravar cards" : "Travar cards"}
          </button>
          <button className={catsOn ? "on" : ""} onClick={() => setCatsOn(!catsOn)} aria-pressed={catsOn}>
            Gatos
          </button>
        </div>
      </header>

      <Board
        handle={board}
        state={state}
        actions={actions}
        popId={popId}
        sparks={sparks}
        cats={catsOn ? CATS : null}
        calm={calm}
        onCardMenu={(id, rect) => setMenu({ kind: "card", id, rect })}
        onBackground={() => setMenu(null)}
      />

      {menu?.kind === "add" && (
        <div className="pop-menu" style={menuStyle(menu.rect)}>
          {(Object.keys(TYPES) as CardType[]).map((type) => (
            <button key={type} className="type" onClick={() => addCard(type)}>
              <i style={{ "--k": TYPES[type].color } as CSSProperties} />
              {TYPES[type].name}
            </button>
          ))}
        </div>
      )}

      {menu?.kind === "card" && card && (
        <div className="pop-menu" style={menuStyle(menu.rect)}>
          <input
            key={card.id + card.version}
            defaultValue={card.title}
            maxLength={60}
            aria-label="Nome do card"
            onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
            onBlur={(e) => {
              const t = e.currentTarget.value.trim();
              if (t) void actions.rename(card.id, t);
            }}
          />
          <div className="swatches">
            {COLORS.map((k) => (
              <button key={k} className={card.color === k ? "on" : ""} style={{ background: k }} aria-label={`Cor ${k}`} onClick={() => void actions.recolor(card.id, k)} />
            ))}
          </div>
          <button
            onClick={() => {
              setMenu(null);
              void actions.pin(card.id, !card.pinned);
            }}
          >
            {card.pinned ? "Soltar" : "Fixar no lugar"}
          </button>
          <button
            onClick={() => {
              setMenu(null);
              void actions.duplicate(card.id);
            }}
          >
            Duplicar
          </button>
          <button
            onClick={() => {
              setMenu(null);
              void actions.remove(card.id);
            }}
          >
            Apagar card
          </button>
        </div>
      )}

      <div id="toast" className={toastOn ? "show" : ""} role="status">
        {notice && (
          <>
            <span>{notice.msg}</span>
            {notice.undo && <button onClick={() => void actions.undo()}>Desfazer</button>}
          </>
        )}
      </div>
    </>
  );
}
