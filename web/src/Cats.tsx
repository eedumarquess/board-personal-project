import { useEffect, useRef, useState } from "react";
import { type CatConfig, catLines } from "./logic";
import { CatSprite } from "./pixels";
import type { BoardState, Card } from "./types";

interface Cat {
  x: number;
  y: number;
  on: string | null; // card em que está sentado
  dx: number; // onde, no topo do card
  wait: number; // próximo pulo (ms)
  hop: { id: string; dx: number; x: number; y: number; start: number } | null;
  say: number;
}

interface Props {
  cats: CatConfig[];
  state: BoardState;
  zoom: () => number;
  calm: boolean;
}

/** Gatos que passeiam pelo topo dos cards. Clique: falam. Arraste: mudam de lugar. */
export function Cats({ cats, state, zoom, calm }: Props) {
  const els = useRef<(HTMLDivElement | null)[]>([]);
  const model = useRef<Cat[]>([]);
  const stateRef = useRef(state);
  const dragging = useRef<number | null>(null);
  const [bubbles, setBubbles] = useState<Record<number, string>>({});

  useEffect(() => {
    stateRef.current = state;
  }, [state]);

  // posição inicial: cada gato num dos primeiros cards
  useEffect(() => {
    const cards = stateRef.current.cards;
    model.current = cats.map((_, i) => {
      const c = cards[(i * 2) % Math.max(1, cards.length)];
      return { x: c ? c.x + 60 : 100 + i * 200, y: c ? c.y - 56 : 0, on: c?.id ?? null, dx: 60 + i * 40, wait: Date.now() + 5000 + i * 3500, hop: null, say: -1 };
    });
  }, [cats]);

  useEffect(() => {
    let frame = 0;
    const tick = (now: number) => {
      const t = Date.now();
      const cards = stateRef.current.cards;
      const byId = (id: string | null) => cards.find((c) => c.id === id);
      model.current.forEach((k, i) => {
        const el = els.current[i];
        if (!el || dragging.current === i) return;
        if (k.hop) {
          const goal = byId(k.hop.id);
          if (!goal) {
            k.hop = null;
            return;
          }
          const f = Math.min(1, (now - k.hop.start) / 800);
          const tx = goal.x + k.hop.dx;
          const ty = goal.y - 56;
          k.x = k.hop.x + (tx - k.hop.x) * f;
          k.y = k.hop.y + (ty - k.hop.y) * f - Math.sin(f * Math.PI) * 90;
          if (f === 1) {
            k.on = goal.id;
            k.dx = k.hop.dx;
            k.hop = null;
          }
        } else {
          const c = byId(k.on);
          if (c) {
            k.x = c.x + Math.min(k.dx, c.w - 50);
            k.y = c.y - 56;
          }
          if (!calm && t > k.wait && dragging.current === null) {
            k.wait = t + 7000 + Math.random() * 9000;
            const taken = new Set(model.current.filter((o) => o !== k).map((o) => o.hop?.id ?? o.on));
            const free = cards.filter((x) => x.id !== k.on && !taken.has(x.id));
            const g = free[Math.floor(Math.random() * free.length)];
            if (g) {
              const dx = 10 + Math.random() * Math.max(0, g.w - 90);
              el.classList.toggle("flip", g.x + dx < k.x);
              k.hop = { id: g.id, dx, x: k.x, y: k.y, start: now };
              k.on = null;
            }
          }
        }
        el.style.left = `${k.x}px`;
        el.style.top = `${k.y}px`;
      });
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [calm]);

  const meow = (i: number) => {
    const k = model.current[i];
    if (!k) return;
    k.say = (k.say + 1) % 4;
    k.wait = Date.now() + 6000;
    setBubbles((b) => ({ ...b, [i]: catLines(cats[i].name, stateRef.current, i)[k.say] }));
    setTimeout(() => setBubbles((b) => ({ ...b, [i]: "" })), 4000);
  };

  const onPointerDown = (i: number) => (e: React.PointerEvent<HTMLDivElement>) => {
    e.stopPropagation();
    e.preventDefault();
    const k = model.current[i];
    if (!k) return;
    const el = e.currentTarget;
    el.setPointerCapture(e.pointerId);
    const sx = e.clientX;
    const sy = e.clientY;
    const ox = k.x;
    const oy = k.y;
    let moved = false;
    dragging.current = i;
    const move = (ev: PointerEvent) => {
      if (!moved && Math.hypot(ev.clientX - sx, ev.clientY - sy) > 6) moved = true;
      if (!moved) return;
      const z = zoom();
      Object.assign(k, { x: ox + (ev.clientX - sx) / z, y: oy + (ev.clientY - sy) / z, on: null, hop: null });
      el.style.left = `${k.x}px`;
      el.style.top = `${k.y}px`;
    };
    const up = () => {
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", up);
      el.removeEventListener("pointercancel", up);
      dragging.current = null;
      if (!moved) return meow(i);
      const under = [...stateRef.current.cards]
        .sort((a: Card, b: Card) => b.z - a.z)
        .find((c) => k.x + 32 > c.x && k.x + 32 < c.x + c.w && k.y + 52 > c.y - 40 && k.y + 52 < c.y + c.h);
      if (under) {
        k.on = under.id;
        k.dx = k.x - under.x;
      }
      k.wait = Date.now() + 15000;
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", up);
  };

  return (
    <>
      {cats.map((c, i) => (
        <div
          key={c.name + i}
          ref={(el) => {
            els.current[i] = el;
          }}
          className="cat"
          role="button"
          aria-label={`${c.name}: clique para ouvir`}
          tabIndex={0}
          onPointerDown={onPointerDown(i)}
          onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && meow(i)}
        >
          <CatSprite coat={c.coat} />
          <b>{c.name}</b>
          {bubbles[i] && (
            <div className="bubble" role="status">
              <b>{c.name}</b>
              {bubbles[i]}
            </div>
          )}
        </div>
      ))}
    </>
  );
}
