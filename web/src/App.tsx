import { type CSSProperties, useEffect, useMemo, useRef, useState } from "react";
import { makeApi } from "./api";
import { Board, type BoardHandle } from "./Board";
import { Config } from "./Config";
import { Diary, NotebookButton } from "./Diario";
import { COLORS, greeting, level, parseCats, tidy } from "./logic";
import { pawUrl } from "./pixels";
import type { CardType } from "./types";
import { useBoard } from "./useBoard";

type Menu = { kind: "config" } | { kind: "card"; id: string; rect: DOMRect } | null;

const NAME = (import.meta.env.VITE_NOME as string | undefined)?.trim() ?? "";
const CATS = parseCats(import.meta.env.VITE_GATOS as string | undefined);
const calm = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

export function App() {
  const api = useMemo(() => makeApi(), []);
  const { state, loadError, notice, sparks, popId, hist, actions } = useBoard(api);
  const [menu, setMenu] = useState<Menu>(null);
  const [diary, setDiary] = useState(false);
  const [toastOn, setToastOn] = useState(false);
  const catsOn = state?.prefs.gatos !== "0";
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
      if (diary) return; // com o caderno aberto, as teclas são dele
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
  }, [actions, diary]);

  // clicar fora fecha o painel de opções
  useEffect(() => {
    if (menu?.kind !== "config") return;
    const outside = (e: PointerEvent) => {
      if (!(e.target as HTMLElement).closest?.(".config")) setMenu(null);
    };
    window.addEventListener("pointerdown", outside, true);
    return () => window.removeEventListener("pointerdown", outside, true);
  }, [menu]);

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
    const t = { missoes: [330, 330], prazos: [340, 340], nota: [220, 190], foto: [230, 300], estudo: [400, 475], ingles: [320, 265], foco: [270, 235], agentes: [340, 310], habitos: [420, 300], evolucao: [460, 365] }[type];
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
        <NotebookButton
          onOpen={() => {
            setMenu(null);
            setDiary(true);
          }}
        />
        <Config
          open={menu?.kind === "config"}
          locked={state.locked}
          cats={catsOn}
          canUndo={hist.canUndo}
          canRedo={hist.canRedo}
          onToggle={() => setMenu(menu?.kind === "config" ? null : { kind: "config" })}
          onAdd={addCard}
          onUndo={() => void actions.undo()}
          onRedo={() => void actions.redo()}
          onArrange={() => {
            setMenu(null);
            void arrange();
          }}
          onLock={(next) => void actions.setLocked(next)}
          onCats={(next) => actions.pref("gatos", next ? "1" : "0")}
        />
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

      {diary && <Diary api={api} today={state.today} onClose={() => setDiary(false)} />}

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
