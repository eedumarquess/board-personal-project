import { type CSSProperties, useEffect, useMemo, useRef, useState } from "react";
import { makeApi } from "./api";
import { Board, type BoardHandle } from "./Board";
import { Config } from "./Config";
import { ColorPicker } from "./Cores";
import { Diary } from "./Diario";
import { COVERS, NotebookForm, Shelf } from "./Estante";
import { greeting, gridStep, level, parseCats, SIZES, sizeOf, snap, tidy } from "./logic";
import { pawUrl } from "./pixels";
import { newCardColor, themeOf } from "./themes";
import type { CardType } from "./types";
import { useBoard } from "./useBoard";

type Menu = { kind: "config" } | { kind: "card"; id: string; rect: DOMRect } | { kind: "caderno"; rect: DOMRect } | null;

const NAME = (import.meta.env.VITE_NOME as string | undefined)?.trim() ?? "";
const CATS = parseCats(import.meta.env.VITE_GATOS as string | undefined);
const calm = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

export function App() {
  const api = useMemo(() => makeApi(), []);
  const { state, loadError, notice, sparks, popId, hist, actions } = useBoard(api);
  const [menu, setMenu] = useState<Menu>(null);
  const [notebookId, setNotebookId] = useState<string | null>(null);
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
      if (notebookId) return; // com o caderno aberto, as teclas são dele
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
  }, [actions, notebookId]);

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
  const notebook = state.notebooks.find((n) => n.id === notebookId);
  const card = menu?.kind === "card" ? state.cards.find((c) => c.id === menu.id) : undefined;
  const cardDef = card && state.cardTypes.find((t) => t.type === card.type);

  const addCard = (type: CardType) => {
    setMenu(null);
    const center = board.current?.center() ?? { x: 400, y: 300 };
    const step = gridStep(state.prefs);
    const def = state!.cardTypes.find((t) => t.type === type)!;
    const { w, h } = sizeOf(def, 1, step);
    const color = newCardColor(themeOf(state!.prefs), def);
    void actions.addCard({ type, w, h, color, x: snap(center.x - w / 2 + Math.random() * 60 - 30, step), y: snap(center.y - h / 2, step) });
  };

  const arrange = async () => {
    const pos = tidy(state.cards, board.current?.width() ?? 1200, gridStep(state.prefs));
    const moves = state.cards
      .map((c) => ({ c, p: pos.get(c.id)! }))
      .filter(({ c, p }) => c.x !== p.x || c.y !== p.y || c.r !== 0)
      .map(({ c, p }) => ({ id: c.id, to: { x: p.x, y: p.y, r: 0 }, from: { x: c.x, y: c.y, r: c.r } }));
    await actions.arrange(moves);
    board.current?.fit();
  };

  const menuStyle = (rect: DOMRect): CSSProperties => ({
    left: Math.max(8, Math.min(rect.left, window.innerWidth - 222)),
    top: Math.max(8, Math.min(rect.bottom + 8, window.innerHeight - 450)),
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
        <Shelf
          notebooks={state.notebooks}
          adding={menu?.kind === "caderno"}
          onOpen={(id) => {
            setMenu(null);
            setNotebookId(id);
          }}
          onAdd={(rect) => setMenu(menu?.kind === "caderno" ? null : { kind: "caderno", rect })}
        />
        <Config
          open={menu?.kind === "config"}
          types={state.cardTypes}
          locked={state.locked}
          cats={catsOn}
          grid={gridStep(state.prefs) > 1}
          theme={themeOf(state.prefs)}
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
          onGrid={(next) => actions.pref("grade", next ? "1" : "0")}
          onTheme={(id) => actions.pref("tema", id)}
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
          <ColorPicker key={card.id} color={card.color} onPick={(color) => void actions.recolor(card.id, color)} />
          {cardDef && (
            <div className="segmentos" role="group" aria-label="Tamanho do card">
              {SIZES.map((s) => {
                const to = sizeOf(cardDef, s.factor, gridStep(state.prefs));
                const on = card.w === to.w && card.h === to.h;
                return (
                  <button
                    key={s.id}
                    className={on ? "on" : ""}
                    aria-pressed={on}
                    aria-label={s.name}
                    title={card.pinned || state.locked ? "Solte o card para mudar o tamanho" : s.name}
                    disabled={card.pinned || state.locked}
                    onClick={() => {
                      if (!on) void actions.setGeometry(card.id, to, { w: card.w, h: card.h });
                    }}
                  >
                    {s.id}
                  </button>
                );
              })}
            </div>
          )}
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

      {menu?.kind === "caderno" && (
        <div className="pop-menu" role="dialog" aria-label="Novo caderno" style={menuStyle(menu.rect)}>
          <NotebookForm
            color={COVERS.find((k) => !state.notebooks.some((n) => n.color === k)) ?? COVERS[0]}
            action="Criar caderno"
            onSave={(name, color) => {
              setMenu(null);
              void actions.addNotebook(name, color);
            }}
          />
        </div>
      )}

      {notebook && (
        <Diary
          key={notebook.id}
          api={api}
          notebook={notebook}
          today={state.today}
          onEdit={(name, color) => void actions.editNotebook(notebook.id, name, color)}
          onStore={() => void actions.storeNotebook(notebook.id)}
          onDelete={() => void actions.deleteNotebook(notebook.id, notebook.name)}
          onClose={() => setNotebookId(null)}
        />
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
