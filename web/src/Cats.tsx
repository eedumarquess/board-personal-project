import { useCallback, useEffect, useRef, useState } from "react";
import { type CatConfig, catLines, catMove, stageOf } from "./logic";
import { CatSprite } from "./pixels";
import { usePlaying } from "./spotify";
import type { BoardState, Card } from "./types";

type Mood = "sentado" | "andando" | "dormindo" | "brincando" | "lambendo" | "esticando" | "carinho" | "dancando";

interface Cat {
  x: number;
  y: number;
  on: string | null; // card em que está sentado
  dx: number; // onde, no topo do card
  wait: number; // quando muda o que está fazendo (ms)
  mood: Mood;
  /** `start` no relógio do requestAnimationFrame, como o do pulo. */
  walk: { from: number; to: number; start: number; dur: number } | null;
  hop: { id: string; dx: number; x: number; y: number; start: number; friend?: number } | null;
  say: number;
}

interface Props {
  cats: CatConfig[];
  state: BoardState;
  zoom: () => number;
  calm: boolean;
}

/** Só mexe no elemento quando ele saiu do lugar, e por transform, que não refaz o layout. */
function place(el: HTMLElement, k: Cat) {
  const at = `translate(${k.x}px,${k.y}px)`;
  if (el.dataset.at === at) return;
  el.dataset.at = at;
  el.style.transform = at;
}

/** Gatos que vivem no topo dos cards. Clique: brincam e falam. Mouse parado: carinho. Arraste: mudam de lugar. */
export function Cats({ cats, state, zoom, calm }: Props) {
  const els = useRef<(HTMLDivElement | null)[]>([]);
  const model = useRef<Cat[]>([]);
  const stateRef = useRef(state);
  const dragging = useRef<number | null>(null);
  const [bubbles, setBubbles] = useState<Record<number, string>>({});
  const [moods, setMoods] = useState<Record<number, Mood>>({});
  const hush = useRef<Record<number, number>>({});
  const petting = useRef<Record<number, number>>({});
  const stage = useRef<string | undefined>(undefined); // o Tocador, enquanto toca
  const dancer = useRef<number | null>(null);
  const playing = usePlaying();

  const setMood = useCallback((k: Cat, i: number, mood: Mood) => {
    k.mood = mood;
    setMoods((m) => (m[i] === mood ? m : { ...m, [i]: mood }));
  }, []);

  useEffect(() => {
    stateRef.current = state;
    stage.current = calm ? undefined : stageOf(state.cards, playing);
  }, [state, playing, calm]);

  // posição inicial: cada gato num dos primeiros cards
  useEffect(() => {
    const cards = stateRef.current.cards;
    model.current = cats.map((_, i) => {
      const c = cards[(i * 2) % Math.max(1, cards.length)];
      return { x: c ? c.x + 60 : 100 + i * 200, y: c ? c.y - 56 : 0, on: c?.id ?? null, dx: 60 + i * 40, wait: Date.now() + 2000 + i * 2500, mood: "sentado" as Mood, walk: null, hop: null, say: -1 };
    });
  }, [cats]);

  useEffect(() => {
    let frame = 0;
    const tick = (now: number) => {
      const t = Date.now();
      const cards = stateRef.current.cards;
      const byId = (id: string | null) => cards.find((c) => c.id === id);

      // começou a música: sobe um gato no Tocador, de preferência quem já está nele. Parou: ele dorme ali
      const show = byId(stage.current ?? null);
      if (show && dancer.current === null && model.current.length) {
        const there = model.current.findIndex((k) => k.on === show.id);
        dancer.current = there >= 0 ? there : Math.floor(Math.random() * model.current.length);
        Object.assign(model.current[dancer.current], { walk: null, wait: 0 });
      } else if (!show && dancer.current !== null) {
        const k = model.current[dancer.current];
        if (k?.mood === "dancando") {
          setMood(k, dancer.current, "dormindo");
          k.wait = t + 12000;
        }
        dancer.current = null;
      }

      model.current.forEach((k, i) => {
        const el = els.current[i];
        if (!el || dragging.current === i) return;

        const jump = (goal: Card, dx: number, friend?: number) => {
          el.dataset.flip = String(goal.x + dx < k.x);
          k.hop = { id: goal.id, dx, x: k.x, y: k.y, start: now, friend };
          k.on = null;
          setMood(k, i, "andando");
        };

        if (k.hop) {
          const goal = byId(k.hop.id);
          if (!goal) {
            k.hop = null;
            setMood(k, i, "sentado");
            return;
          }
          const f = Math.min(1, (now - k.hop.start) / 800);
          const tx = goal.x + k.hop.dx;
          const ty = goal.y - 56;
          k.x = k.hop.x + (tx - k.hop.x) * f;
          k.y = k.hop.y + (ty - k.hop.y) * f - Math.sin(f * Math.PI) * 90;
          if (f === 1) {
            const { dx, friend } = k.hop;
            const other = friend === undefined ? undefined : model.current[friend];
            k.on = goal.id;
            k.dx = dx;
            k.hop = null;
            if (friend !== undefined && other?.on === goal.id) {
              el.dataset.flip = String(other.dx < dx);
              if (other.mood === "dormindo") {
                // o amigo está dormindo: deita junto
                setMood(k, i, "dormindo");
                k.wait = other.wait + 500;
              } else {
                other.walk = null;
                for (const [cat, n] of [[k, i], [other, friend]] as const) {
                  setMood(cat, n, "carinho");
                  cat.wait = t + 2600;
                }
              }
            } else if (k.mood === "andando") {
              setMood(k, i, "sentado");
            }
          }
        } else {
          const c = byId(k.on);
          if (k.walk) {
            const f = Math.min(1, (now - k.walk.start) / k.walk.dur);
            k.dx = k.walk.from + (k.walk.to - k.walk.from) * f;
            if (f === 1) {
              k.walk = null;
              setMood(k, i, "sentado");
            }
          }
          if (c) {
            k.x = c.x + Math.min(k.dx, c.w - 50);
            k.y = c.y - 56;
          }
          if (t > k.wait && !k.walk) {
            if (show && i === dancer.current) {
              // carinho, brincadeira ou arrasto só interrompem: ele volta para a música
              if (k.on !== show.id) jump(show, 20);
              else if (k.mood !== "dancando") setMood(k, i, "dancando");
            } else if (k.mood === "dormindo") {
              setMood(k, i, "esticando");
              k.wait = t + 1600;
            } else if (k.mood !== "sentado" && k.mood !== "andando") {
              setMood(k, i, "sentado");
              k.wait = t + 1500 + Math.random() * 2000;
            } else if (!calm && dragging.current === null) {
              const hour = new Date().getHours();
              const move = catMove(Math.random(), hour >= 22 || hour < 7);
              k.wait = t + 3000 + Math.random() * 5000;
              const friends = model.current.flatMap((o, n) => (o !== k && !o.hop && o.on && o.on !== k.on ? [n] : []));
              const friend = friends[Math.floor(Math.random() * friends.length)];
              const theirs = move === "visitar" && friend !== undefined ? byId(model.current[friend].on) : undefined;

              if (move === "dormir") {
                setMood(k, i, "dormindo");
                k.wait = t + 8000 + Math.random() * 10000;
              } else if (move === "lamber") {
                setMood(k, i, "lambendo");
                k.wait = t + 2500 + Math.random() * 2000;
              } else if (move === "andar" && c) {
                const from = Math.min(k.dx, c.w - 50);
                const to = Math.random() * Math.max(0, c.w - 70);
                const dur = Math.max(600, (Math.abs(to - from) / 45) * 1000);
                el.dataset.flip = String(to < from);
                k.walk = { from, to, start: now, dur };
                k.wait = t + dur + 1500 + Math.random() * 3000;
                setMood(k, i, "andando");
              } else if (theirs) {
                // para ao lado do amigo
                const at = Math.min(model.current[friend].dx, theirs.w - 50);
                jump(theirs, Math.max(0, Math.min(at >= 60 ? at - 60 : at + 60, theirs.w - 50)), friend);
              } else {
                const taken = new Set(model.current.filter((o) => o !== k).map((o) => o.hop?.id ?? o.on));
                const free = cards.filter((x) => x.id !== k.on && !taken.has(x.id));
                const g = free[Math.floor(Math.random() * free.length)];
                if (g) jump(g, 10 + Math.random() * Math.max(0, g.w - 90));
              }
            }
          }
        }
        place(el, k);
      });
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [calm, setMood]);

  const speak = (i: number, text: string, ms: number) => {
    setBubbles((b) => ({ ...b, [i]: text }));
    clearTimeout(hush.current[i]);
    hush.current[i] = window.setTimeout(() => setBubbles((b) => ({ ...b, [i]: "" })), ms);
  };

  const play = (i: number) => {
    const k = model.current[i];
    if (!k) return;
    k.say = (k.say + 1) % 5;
    k.walk = null;
    k.wait = Date.now() + 2600;
    setMood(k, i, "brincando");
    speak(i, catLines(cats[i].name, stateRef.current, i)[k.say], 4000);
  };

  // carinho: o mouse parado em cima por um instante (no toque, o gesto é o clique)
  const onPointerEnter = (i: number) => (e: React.PointerEvent) => {
    if (e.pointerType !== "mouse") return;
    clearTimeout(petting.current[i]);
    petting.current[i] = window.setTimeout(() => {
      const k = model.current[i];
      if (!k || k.hop || k.mood === "brincando" || dragging.current !== null) return;
      k.walk = null;
      k.wait = Date.now() + 2600;
      setMood(k, i, "carinho");
      speak(i, "Prrrrr…", 2400);
    }, 600);
  };

  const onPointerDown = (i: number) => (e: React.PointerEvent<HTMLDivElement>) => {
    e.stopPropagation();
    e.preventDefault();
    clearTimeout(petting.current[i]);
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
      k.walk = null;
      setMood(k, i, "sentado");
      const z = zoom();
      Object.assign(k, { x: ox + (ev.clientX - sx) / z, y: oy + (ev.clientY - sy) / z, on: null, hop: null });
      place(el, k);
    };
    const up = () => {
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", up);
      el.removeEventListener("pointercancel", up);
      dragging.current = null;
      if (!moved) return play(i);
      const under = [...stateRef.current.cards]
        .sort((a: Card, b: Card) => b.z - a.z)
        .find((c) => k.x + 32 > c.x && k.x + 32 < c.x + c.w && k.y + 52 > c.y - 40 && k.y + 52 < c.y + c.h);
      if (under) {
        k.on = under.id;
        k.dx = k.x - under.x;
      }
      k.wait = Date.now() + 5000;
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", up);
  };

  return (
    <>
      {cats.map((c, i) => {
        const mood = moods[i] ?? "sentado";
        return (
          <div
            key={c.name + i}
            ref={(el) => {
              els.current[i] = el;
            }}
            className={`cat ${mood}`}
            role="button"
            aria-label={`${c.name}: clique para brincar`}
            tabIndex={0}
            onPointerDown={onPointerDown(i)}
            onPointerEnter={onPointerEnter(i)}
            onPointerLeave={() => clearTimeout(petting.current[i])}
            onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && play(i)}
          >
            <CatSprite coat={c.coat} pose={mood} />
            {mood === "dormindo" && (
              <span className="zzz" aria-hidden="true">
                <i>z</i>
                <i>z</i>
                <i>Z</i>
              </span>
            )}
            {mood === "carinho" && (
              <span className="zzz hearts" aria-hidden="true">
                <i>♥</i>
                <i>♥</i>
                <i>♥</i>
              </span>
            )}
            {mood === "dancando" && (
              <span className="zzz notas" aria-hidden="true">
                <i>♪</i>
                <i>♫</i>
                <i>♪</i>
              </span>
            )}
            {mood === "brincando" && <span className="yarn" aria-hidden="true" />}
            <b>{c.name}</b>
            {bubbles[i] && (
              <div className="bubble" role="status">
                <b>{c.name}</b>
                {bubbles[i]}
              </div>
            )}
          </div>
        );
      })}
    </>
  );
}
