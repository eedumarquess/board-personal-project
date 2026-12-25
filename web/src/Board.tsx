import { type CSSProperties, type KeyboardEvent, type PointerEvent, type Ref, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import { BODIES } from "./Bodies";
import { Cats } from "./Cats";
import { type CatConfig, type Edge, fitCamera, gridStep, resizeRect, restTilt, snap, titleOf, toWorld, validCamera, zoomAt } from "./logic";
import { legible } from "./palettes";
import { pageTexture } from "./pixels";
import { dotColor, themeOf } from "./themes";
import type { BoardState, Camera, Card } from "./types";
import type { BoardActions, Spark } from "./useBoard";

// texto de alerta e de feito dentro do card, escurecidos conforme a cor dele
const RED = "#c92f45"; // o --red do styles.css
const GREEN = "#2f7d45";

// alças de redimensionar; o canto de baixo à direita é o .grip, que fica à vista
const EDGES: Edge[] = ["n", "s", "e", "w", "ne", "nw", "sw"];

export interface BoardHandle {
  /** Centro da tela em coordenadas do mural. */
  center(): { x: number; y: number };
  width(): number;
  fit(): void;
  zoom(factor: number): void;
}

interface Props {
  state: BoardState;
  actions: BoardActions;
  popId: string | null;
  sparks: Spark[];
  cats: CatConfig[] | null;
  calm: boolean;
  onCardMenu(id: string, anchor: DOMRect): void;
  onBackground(): void;
  handle: Ref<BoardHandle>;
}

type Drag =
  | { kind: "pan"; sx: number; sy: number }
  | { kind: "pinch"; d: number }
  | { kind: "move" | "size"; edge: Edge; card: Card; el: HTMLElement; px: number; py: number; last: number; tilt: number; moved: boolean; x: number; y: number; w: number; h: number };

function loadCamera(saved: string | undefined): Camera | null {
  try {
    const c: unknown = JSON.parse(saved ?? "null");
    return validCamera(c) ? c : null;
  } catch {
    return null;
  }
}

export function Board({ state, actions, popId, sparks, cats, calm, onCardMenu, onBackground, handle }: Props) {
  const view = useRef<HTMLElement>(null);
  const world = useRef<HTMLDivElement>(null);
  const texture = useRef<HTMLDivElement>(null);
  const dots = useRef<HTMLDivElement>(null);
  const goal = useRef<Camera | null>(null); // para onde a câmera está deslizando
  const gliding = useRef(0);
  // a câmera fica no banco; tela estreita guarda a sua, para o celular não herdar o zoom do PC
  const [camKey] = useState(() => (window.innerWidth < 700 ? "camera-celular" : "camera"));
  const [initial] = useState(() => loadCamera(state.prefs[camKey]));
  const cam = useRef<Camera>(initial ?? { x: 0, y: 0, z: 1 });
  const placed = useRef(initial !== null);
  const saving = useRef(0);
  const drag = useRef<Drag | null>(null);
  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const stateRef = useRef(state);
  const [tip, setTip] = useState(true);
  const theme = themeOf(state.prefs);
  const texturing = useMemo(() => pageTexture(theme), [theme]);

  useEffect(() => {
    stateRef.current = state;
  }, [state]);

  /** Os pontos da grade só aparecem enquanto um card está na mão. */
  const showGrid = (on: boolean) => {
    const el = dots.current;
    const step = gridStep(stateRef.current.prefs);
    if (!el) return;
    el.classList.toggle("on", on && step > 1);
    if (!on) return;
    const { x, y, z } = cam.current;
    el.style.backgroundSize = `${step * z}px ${step * z}px`;
    el.style.backgroundPosition = `${x - (step * z) / 2}px ${y - (step * z) / 2}px`;
  };

  const apply = useCallback((c: Camera) => {
    cam.current = c;
    if (world.current) world.current.style.transform = `translate(${c.x}px,${c.y}px) scale(${c.z})`;
    if (texture.current) {
      // a cortiça anda por transform, no máximo um ladrilho: não é redesenhada a cada quadro
      const tile = 256 * c.z;
      const wrap = (v: number) => (((v % tile) + tile) % tile) - tile;
      texture.current.style.backgroundSize = `${tile}px`;
      texture.current.style.transform = `translate(${wrap(c.x)}px,${wrap(c.y)}px)`;
    }
    // arrastar muda a câmera a cada quadro: grava só quando ela para
    clearTimeout(saving.current);
    saving.current = window.setTimeout(() => actions.pref(camKey, JSON.stringify(c)), 400);
  }, [actions, camKey]);

  const stopGlide = useCallback(() => {
    cancelAnimationFrame(gliding.current);
    goal.current = null;
  }, []);

  /** Leva a câmera até lá deslizando; um novo destino no meio do caminho só muda o rumo. */
  const glide = useCallback(
    (to: Camera) => {
      if (calm) return apply(to);
      const moving = goal.current !== null;
      goal.current = to;
      if (moving) return;
      let last = performance.now();
      const tick = (now: number) => {
        const g = goal.current;
        if (!g) return;
        const k = 1 - Math.exp(-Math.max(0, now - last) / 70);
        last = now;
        const c = cam.current;
        const next = { x: c.x + (g.x - c.x) * k, y: c.y + (g.y - c.y) * k, z: c.z + (g.z - c.z) * k };
        if (Math.abs(g.x - next.x) + Math.abs(g.y - next.y) < 0.5 && Math.abs(g.z - next.z) < 0.0005) {
          goal.current = null;
          return apply(g);
        }
        apply(next);
        gliding.current = requestAnimationFrame(tick);
      };
      gliding.current = requestAnimationFrame(tick);
    },
    [apply, calm],
  );
  useEffect(() => stopGlide, [stopGlide]);

  const size = () => ({ w: view.current?.clientWidth ?? 1000, h: view.current?.clientHeight ?? 700 });
  const fit = useCallback(
    (min?: number) => {
      const { w, h } = size();
      const to = fitCamera(stateRef.current.cards, w, h, min);
      if (min === undefined) glide(to);
      else apply(to);
    },
    [apply, glide],
  );
  const zoomBy = useCallback(
    (f: number, px?: number, py?: number) => {
      const { w, h } = size();
      glide(zoomAt(goal.current ?? cam.current, f, px ?? w / 2, py ?? h / 2));
    },
    [glide],
  );

  useImperativeHandle(handle, () => ({
    center: () => {
      const { w, h } = size();
      return toWorld(cam.current, w / 2, h / 2);
    },
    width: () => size().w,
    fit: () => fit(),
    zoom: (f) => zoomBy(f),
  }));

  // primeira vez: enquadra o quadro inteiro
  useEffect(() => {
    if (placed.current) return apply(cam.current);
    placed.current = true;
    if (size().w < 700) apply({ x: 0, y: 40, z: 0.8 });
    else fit(0.4);
  }, [apply, fit]);

  // roda do mouse/trackpad: zoom no cursor, exceto rolando a lista de um card
  useEffect(() => {
    const el = view.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      const b = (e.target as HTMLElement).closest(".body, textarea");
      if (b && b.scrollHeight > b.clientHeight + 1 && !e.ctrlKey) return;
      e.preventDefault();
      const r = el.getBoundingClientRect();
      zoomBy(Math.exp(-e.deltaY * 0.0012), e.clientX - r.left, e.clientY - r.top);
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [zoomBy]);

  const local = (e: { clientX: number; clientY: number }) => {
    const r = view.current!.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };

  const onPointerDown = (e: PointerEvent<HTMLElement>) => {
    const t = e.target as HTMLElement;
    if (t.closest("#zoom, .cat")) return;
    stopGlide();
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const cardEl = t.closest<HTMLElement>(".card");
    if (cardEl) {
      const card = stateRef.current.cards.find((c) => c.id === cardEl.dataset.id);
      if (!card) return;
      actions.raise(card.id);
      const grip = t.closest<HTMLElement>("[data-edge]");
      const head = !!t.closest(".head") && !t.closest("button");
      if ((!grip && !head) || card.pinned || stateRef.current.locked) return; // clique normal no conteúdo
      const p = local(e);
      const w = toWorld(cam.current, p.x, p.y);
      const edge = (grip?.dataset.edge ?? "se") as Edge;
      drag.current = { kind: grip ? "size" : "move", edge, card, el: cardEl, px: w.x, py: w.y, last: w.x, tilt: 0, moved: false, x: card.x, y: card.y, w: card.w, h: card.h };
      if (!grip) cardEl.classList.add("drag");
    } else if (pointers.current.size === 2) {
      const [a, b] = [...pointers.current.values()];
      drag.current = { kind: "pinch", d: Math.hypot(a.x - b.x, a.y - b.y) };
    } else {
      drag.current = { kind: "pan", sx: e.clientX - cam.current.x, sy: e.clientY - cam.current.y };
      view.current?.classList.add("panning");
      onBackground();
    }
    e.preventDefault();
    if (document.activeElement instanceof HTMLElement && document.activeElement !== document.body) document.activeElement.blur();
    view.current?.setPointerCapture(e.pointerId);
  };

  const onPointerMove = (e: PointerEvent<HTMLElement>) => {
    if (pointers.current.has(e.pointerId)) pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const d = drag.current;
    if (!d) return;
    if (d.kind === "pan") return apply({ ...cam.current, x: e.clientX - d.sx, y: e.clientY - d.sy });
    if (d.kind === "pinch") {
      if (pointers.current.size < 2) return;
      const [a, b] = [...pointers.current.values()];
      const dist = Math.hypot(a.x - b.x, a.y - b.y);
      const mid = local({ clientX: (a.x + b.x) / 2, clientY: (a.y + b.y) / 2 });
      apply(zoomAt(cam.current, dist / d.d, mid.x, mid.y)); // os dedos já dão a suavidade
      d.d = dist;
      return;
    }
    const p = local(e);
    const w = toWorld(cam.current, p.x, p.y);
    if (!d.moved) showGrid(true);
    d.moved = true;
    setTip(false);
    const step = gridStep(stateRef.current.prefs);
    if (d.kind === "move") {
      d.x = snap(d.card.x + w.x - d.px, step);
      d.y = snap(d.card.y + w.y - d.py, step);
      d.el.style.translate = `${d.x - d.card.x}px ${d.y - d.card.y}px`;
      d.tilt = Math.max(-9, Math.min(9, d.tilt * 0.8 + (w.x - d.last) * 0.5));
      d.last = w.x;
      if (!calm) d.el.style.setProperty("--tilt", `${d.tilt}deg`);
    } else {
      Object.assign(d, resizeRect(d.card, d.edge, w.x - d.px, w.y - d.py, step));
      d.el.style.left = `${d.x}px`;
      d.el.style.top = `${d.y}px`;
      d.el.style.width = `${d.w}px`;
      d.el.style.height = `${d.h}px`;
    }
  };

  const endDrag = (e: PointerEvent<HTMLElement>) => {
    pointers.current.delete(e.pointerId);
    const d = drag.current;
    if (!d) return;
    drag.current = null;
    view.current?.classList.remove("panning");
    if (d.kind === "pan" || d.kind === "pinch") return;
    d.el.classList.remove("drag");
    d.el.style.removeProperty("--tilt");
    d.el.style.translate = "";
    showGrid(false);
    if (!d.moved) return;
    const c = d.card;
    const shifted = d.x !== c.x || d.y !== c.y;
    // com encaixe, um arrasto curto pode terminar onde começou: não há o que gravar
    if (!shifted && d.w === c.w && d.h === c.h) return;
    if (d.kind === "move") void actions.setGeometry(c.id, { x: d.x, y: d.y, r: restTilt(Math.random()) }, { x: c.x, y: c.y, r: c.r });
    else if (shifted) void actions.setGeometry(c.id, { x: d.x, y: d.y, w: d.w, h: d.h }, { x: c.x, y: c.y, w: c.w, h: c.h });
    else void actions.setGeometry(c.id, { w: d.w, h: d.h }, { w: c.w, h: c.h });
  };

  const onHeadKey = (c: Card) => (e: KeyboardEvent<HTMLElement>) => {
    const step = ({ ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] } as Record<string, number[]>)[e.key];
    if (!step || e.target !== e.currentTarget || c.pinned || state.locked) return;
    e.preventDefault();
    // na grade a seta anda uma casa; fora dela, 10
    const grid = gridStep(state.prefs);
    const by = grid > 1 ? grid : 10;
    const to = { x: snap(c.x + step[0] * by, grid), y: snap(c.y + step[1] * by, grid), r: c.r };
    void actions.setGeometry(c.id, to, { x: c.x, y: c.y, r: c.r });
  };

  return (
    <main
      id="view"
      ref={view}
      style={{ "--cork": theme.background, "--wood": theme.frame, "--pontos": dotColor(theme.background) } as CSSProperties}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
    >
      <div id="fundo" ref={texture} style={{ backgroundImage: texturing }} />
      <div id="grade" ref={dots} />
      <div id="world" ref={world}>
        {state.cards.map((c) => {
          const Body = BODIES[c.type];
          const fixed = c.pinned || state.locked;
          const style = { left: c.x, top: c.y, width: c.w, height: c.h, zIndex: c.z, "--c": c.color, "--alerta": legible(RED, c.color), "--certo": legible(GREEN, c.color), "--r": `${c.r}deg` } as CSSProperties;
          return (
            <section key={c.id} data-id={c.id} className={`card t-${c.type} ${fixed ? "fixed" : ""} ${popId === c.id && !calm ? "pop" : ""}`} style={style}>
              <i className="pin" />
              <div className="head" tabIndex={0} aria-label={`${c.title}: use as setas para mover`} onKeyDown={onHeadKey(c)}>
                <h2>{titleOf(c, state.cardTypes)}</h2>
                <button aria-label="Opções do card" onClick={(e) => onCardMenu(c.id, e.currentTarget.getBoundingClientRect())}>
                  ⋯
                </button>
              </div>
              <div className="body">
                <Body card={c} state={state} actions={actions} />
              </div>
              {EDGES.map((edge) => (
                <i key={edge} className={`edge ${edge}`} data-edge={edge} />
              ))}
              <i className="grip" data-edge="se" />
            </section>
          );
        })}
        {cats && <Cats cats={cats} state={state} zoom={() => cam.current.z} calm={calm} />}
        {!calm &&
          sparks.flatMap((s) =>
            Array.from({ length: 14 }, (_, i) => (
              <i
                key={`${s.id}-${i}`}
                className="spark"
                style={
                  {
                    left: s.x,
                    top: s.y,
                    background: ["#ffd166", "#7bd389", "#e84855", "#fff"][i % 4],
                    "--dx": `${Math.cos((i / 14) * 6.28) * 60}px`,
                    "--dy": `${Math.sin((i / 14) * 6.28) * 60}px`,
                  } as CSSProperties
                }
              />
            )),
          )}
      </div>
      {tip && <div id="tip">Segure o topo de um card para mover. Arraste o fundo para andar pelo mural.</div>}
      <div id="zoom">
        <button onClick={() => zoomBy(0.8)} aria-label="Afastar">
          −
        </button>
        <button onClick={() => fit()}>Ver tudo</button>
        <button onClick={() => zoomBy(1.25)} aria-label="Aproximar">
          +
        </button>
      </div>
    </main>
  );
}
