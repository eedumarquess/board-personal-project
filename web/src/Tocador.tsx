import { type CSSProperties, type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from "react";
import type { BodyProps } from "./Bodies";
import { mmss } from "./logic";
import { Pixels } from "./pixels";
import { openUrl, type Player, type Playlist, positionAt, spotify, type Track, useHoldPlayer, usePlayer } from "./spotify";
import "./tocador.css";

// ---------------------------------------------------------------- desenhos

const NEXT = ["##......##", "####....##", "######..##", "#######.##", "######..##", "####....##", "##......##"];
const ICONS = {
  play: ["##.....", "####...", "######.", "#######", "######.", "####...", "##....."],
  pause: ["##...##", "##...##", "##...##", "##...##", "##...##", "##...##", "##...##"],
  next: NEXT,
  previous: NEXT.map((l) => [...l].reverse().join("")),
  list: ["##.######", "##.######", ".........", "##.######", "##.######", ".........", "##.######"],
  shuffle: ["......#..", "##..####.", "..##..#..", "...##....", "..##..#..", "##..####.", "......#.."],
  sound: ["...#...", "..##..#", "####.#.", "####.#.", "####.#.", "..##..#", "...#..."],
};
const Icon = ({ name }: { name: keyof typeof ICONS }) => <Pixels map={ICONS[name]} pal={{ "#": "currentColor" }} />;

/** A roda em degraus, 49 pixels de lado: um traçado por cor, em vez de 2 mil retângulos. */
const WHEEL = (() => {
  const paths: Record<string, string> = {};
  for (let y = 0; y < 49; y++)
    for (let x = 0; x < 49; x++) {
      const d = Math.hypot(x - 24, y - 24);
      if (d > 24.4) continue;
      const low = y > 24;
      const color = d > 23.3 ? "#1b1226" : d > 9.6 ? (low && d > 21.6 ? "#d3c6a4" : "#f8efd6") : d > 8.5 ? "#1b1226" : low && d > 7.2 ? "#dba93c" : "#ffd166";
      paths[color] = `${paths[color] ?? ""}M${x} ${y}h1.04v1.04h-1.04z`;
    }
  return Object.entries(paths);
})();

/** Ícone oficial do Spotify. As regras da marca não deixam mudar cor nem forma. */
const SpotifyLogo = () => (
  <svg viewBox="0 0 24 24" aria-hidden="true">
    <path
      fill="#1ED760"
      d="M12 0C5.4 0 0 5.4 0 12s5.4 12 12 12 12-5.4 12-12S18.66 0 12 0zm5.521 17.34c-.24.359-.66.48-1.021.24-2.82-1.74-6.36-2.101-10.561-1.141-.418.122-.779-.179-.899-.539-.12-.421.18-.78.54-.9 4.56-1.021 8.52-.6 11.64 1.32.42.18.479.659.301 1.02zm1.44-3.3c-.301.42-.841.6-1.262.3-3.239-1.98-8.159-2.58-11.939-1.38-.479.12-1.02-.12-1.14-.6-.12-.48.12-1.021.6-1.141C9.6 9.9 15 10.561 18.72 12.84c.361.181.54.78.241 1.2zm.12-3.36C15.24 8.4 8.82 8.16 5.16 9.301c-.6.179-1.2-.181-1.38-.721-.18-.601.18-1.2.72-1.381 4.26-1.26 11.28-1.02 15.721 1.621.539.3.719 1.02.419 1.56-.299.421-1.02.599-1.559.3z"
    />
  </svg>
);

// ---------------------------------------------------------------- partes do visor

/** Título comprido corre de um lado para o outro. */
function Marquee({ text }: { text: string }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = box.current!;
    const measure = () => {
      const over = (el.firstElementChild as HTMLElement).offsetWidth - el.clientWidth;
      el.classList.toggle("corre", over > 2);
      el.style.setProperty("--d", `${-over}px`);
      el.style.setProperty("--t", `${3 + over / 22}s`);
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [text]);
  return (
    <div className="toc-tit" ref={box} title={text}>
      <span>{text}</span>
    </div>
  );
}

const pct = (v: number) => ({ "--p": `${v}%` }) as CSSProperties;

function Progress({ p }: { p: Player }) {
  const [now, setNow] = useState(() => Date.now());
  const [drag, setDrag] = useState<number | null>(null);
  useEffect(() => {
    setNow(Date.now());
    if (!p.playing) return;
    const id = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(id);
  }, [p.playing, p.at]);

  const total = p.track?.duration ?? 0;
  const pos = drag ?? positionAt(p, now);
  const commit = () => {
    if (drag === null) return;
    void spotify.seek(drag);
    setDrag(null);
  };
  return (
    <div className="toc-tempo">
      <span>{mmss(Math.floor(pos / 1000)).replace(/^0/, "")}</span>
      <input
        type="range"
        min={0}
        max={total || 1}
        step={1000}
        value={pos}
        disabled={!total}
        style={pct(total ? (pos / total) * 100 : 0)}
        aria-label="Posição na música"
        aria-valuetext={mmss(Math.floor(pos / 1000))}
        onChange={(e) => setDrag(Number(e.target.value))}
        onPointerUp={commit}
        onKeyUp={commit}
        onBlur={commit}
      />
      <span>{mmss(Math.floor(total / 1000)).replace(/^0/, "")}</span>
    </div>
  );
}

// ritmo de enfeite: o SDK não entrega o som, então as barras não seguem a música
const EQ = Array.from({ length: 18 }, (_, i) => ({ "--v": `${(0.28 + ((i * 37) % 11) / 28).toFixed(2)}s`, "--a": `-${((i * 53) % 17) / 10}s`, "--alto": `${(i * 29) % 46}%` }) as CSSProperties);

interface Row {
  key: string;
  label: string;
  note?: string;
  current?: boolean;
  act: () => void;
}

function List({ rows, sel, onPick }: { rows: Row[]; sel: number; onPick: (i: number) => void }) {
  const box = useRef<HTMLOListElement>(null);
  // sem scrollIntoView: ele rolaria também o mural atrás do card
  useEffect(() => {
    const ol = box.current;
    const li = ol?.children[sel] as HTMLElement | undefined;
    if (!ol || !li) return;
    const top = li.offsetTop - ol.offsetTop;
    if (top < ol.scrollTop) ol.scrollTop = top;
    else if (top + li.offsetHeight > ol.scrollTop + ol.clientHeight) ol.scrollTop = top + li.offsetHeight - ol.clientHeight;
  }, [sel, rows]);
  // a roda do mouse rola a lista em vez de dar zoom no mural
  useEffect(() => {
    const ol = box.current!;
    const stop = (e: WheelEvent) => {
      if (!e.ctrlKey) e.stopPropagation();
    };
    ol.addEventListener("wheel", stop, { passive: true });
    return () => ol.removeEventListener("wheel", stop);
  }, []);
  return (
    <ol className="toc-lista" ref={box}>
      {rows.map((r, i) => (
        <li key={r.key}>
          <button className={`${r.current ? "atual" : ""} ${i === sel ? "sel" : ""}`} aria-current={r.current || undefined} onClick={() => onPick(i)}>
            <span>{r.label}</span>
            {r.note && <small>{r.note}</small>}
          </button>
        </li>
      ))}
    </ol>
  );
}

// ---------------------------------------------------------------- a roda

interface WheelProps {
  /** n > 0 é sentido horário ou para cima; `spin` diz que veio do giro. */
  onStep(n: number, spin: boolean): void;
  children: React.ReactNode;
}

/** Girar 15 graus é um passo; menos que isso continua sendo clique no botão de baixo do dedo. */
function Wheel({ onStep, children }: WheelProps) {
  const box = useRef<HTMLDivElement>(null);
  const spin = useRef<{ angle: number; sum: number } | null>(null);
  const spun = useRef(false);
  const step = useRef(onStep);
  useEffect(() => {
    step.current = onStep;
  });

  useEffect(() => {
    const el = box.current!;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      e.stopPropagation(); // senão o mural dá zoom
      step.current(e.deltaY < 0 ? 1 : -1, false);
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, []);

  const angle = (e: PointerEvent) => {
    const r = box.current!.getBoundingClientRect();
    return (Math.atan2(e.clientY - r.top - r.height / 2, e.clientX - r.left - r.width / 2) * 180) / Math.PI;
  };
  const release = () => {
    spin.current = null;
    box.current?.classList.remove("girando");
  };
  return (
    <div
      className="toc-roda"
      ref={box}
      onPointerDown={(e) => {
        spun.current = false;
        if (!(e.target as HTMLElement).closest(".meio")) spin.current = { angle: angle(e), sum: 0 };
      }}
      onPointerMove={(e) => {
        const s = spin.current;
        if (!s) return;
        const a = angle(e);
        s.sum += ((a - s.angle + 540) % 360) - 180;
        s.angle = a;
        const n = Math.trunc(s.sum / 15);
        if (!n) return;
        if (!spun.current) {
          spun.current = true;
          box.current!.setPointerCapture(e.pointerId);
          box.current!.classList.add("girando");
        }
        s.sum -= n * 15;
        onStep(n, true);
      }}
      onPointerUp={release}
      onPointerCancel={release}
      onClickCapture={(e) => {
        if (spun.current) e.stopPropagation();
        spun.current = false;
      }}
      onKeyDown={(e: KeyboardEvent) => {
        const n = { ArrowUp: 1, ArrowDown: -1 }[e.key];
        if (!n) return;
        e.preventDefault();
        onStep(n, false);
      }}
    >
      <svg viewBox="0 0 49 49" shapeRendering="crispEdges" aria-hidden="true">
        {WHEEL.map(([color, d]) => (
          <path key={color} fill={color} d={d} />
        ))}
      </svg>
      {children}
    </div>
  );
}

// ---------------------------------------------------------------- o card

type Screen = "tocando" | "musicas" | "playlists";

const VOLUME_PREF = "tocador-volume";
const local = () => ["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);

function savedPlaylist(v: unknown): Playlist | null {
  const p = v as Playlist | undefined;
  return p && typeof p.id === "string" && typeof p.uri === "string" && typeof p.name === "string" ? p : null;
}

export function Tocador({ card, state, actions }: BodyProps) {
  const savedVolume = Number(state.prefs[VOLUME_PREF] ?? 60);
  useHoldPlayer(Number.isFinite(savedVolume) ? savedVolume : 60);
  const p = usePlayer();
  const playlist = savedPlaylist(card.content.playlist);

  const [screen, setScreen] = useState<Screen>("tocando");
  const [sel, setSel] = useState(0);
  const [lists, setLists] = useState<Playlist[] | null>(null);
  const [songs, setSongs] = useState<{ id: string; tracks: Track[] } | null>(null);
  const [loadError, setLoadError] = useState("");
  const [showVolume, setShowVolume] = useState(false);
  const hide = useRef(0);
  const save = useRef(0);
  useEffect(() => () => clearTimeout(hide.current), []);

  const ready = p.phase === "pronto";
  const view: Screen = ready ? screen : "tocando";

  // carrega o que a tela aberta mostra
  const listId = view === "musicas" ? playlist?.id : undefined;
  useEffect(() => {
    if (view === "tocando") return;
    let alive = true;
    setLoadError("");
    const job = view === "playlists" ? spotify.playlists().then((l) => alive && setLists(l)) : listId ? spotify.tracks(listId).then((t) => alive && setSongs({ id: listId, tracks: t })) : null;
    job?.catch((err: unknown) => alive && setLoadError(err instanceof Error ? err.message : "Não consegui carregar."));
    return () => {
      alive = false;
    };
  }, [view, listId]);

  const go = (s: Screen) => {
    setScreen(s);
    const at = s === "musicas" && songs && songs.id === playlist?.id ? songs.tracks.findIndex((t) => t.uri === p.track?.uri) : -1;
    setSel(at + 1); // a primeira linha das músicas é "trocar de playlist"
  };

  const pick = (pl: Playlist) => {
    if (pl.id !== playlist?.id) void actions.setContent(card.id, { ...card.content, playlist: pl }, card.content, "trocar a playlist");
    void spotify.playList(pl);
    setScreen("tocando");
  };

  let rows: Row[] | null = null;
  if (view === "musicas" && playlist && songs?.id === playlist.id) {
    rows = [
      { key: "voltar", label: "‹ Trocar de playlist", act: () => go("playlists") },
      ...songs.tracks.map((t, i) => ({
        key: `${i}-${t.uri}`,
        label: t.name,
        note: mmss(Math.floor(t.duration / 1000)).replace(/^0/, ""),
        current: t.uri === p.track?.uri,
        act: () => {
          void spotify.playTrack(playlist, t.uri);
          setScreen("tocando");
        },
      })),
    ];
  } else if (view === "playlists" && lists) {
    rows = [
      ...lists.map((l) => ({ key: l.id, label: l.name, current: l.id === playlist?.id, act: () => pick(l) })),
      { key: "sair", label: "Sair do Spotify", act: () => void spotify.logout().then(() => setScreen("tocando")) },
    ];
  }

  const changeVolume = (v: number) => {
    const volume = Math.max(0, Math.min(100, Math.round(v)));
    spotify.setVolume(volume);
    setShowVolume(true);
    clearTimeout(hide.current);
    hide.current = window.setTimeout(() => setShowVolume(false), 1100);
    if (p.device || !p.hasVolume) return; // o volume do celular é do celular
    clearTimeout(save.current);
    save.current = window.setTimeout(() => actions.pref(VOLUME_PREF, String(volume)), 800);
  };

  const step = (n: number, spin: boolean) => {
    if (!ready) return;
    // na lista, girar no sentido horário desce e a seta para cima sobe
    if (rows) setSel((s) => Math.max(0, Math.min(rows.length - 1, s + (spin ? n : -n))));
    else if (view === "tocando") changeVolume(spotify.get().volume + n * 4);
  };

  const toggle = () => {
    if (!p.here && !p.device && !playlist) go("playlists");
    else void spotify.toggle(playlist);
  };
  const toggleList = () => (view === "tocando" ? go(playlist ? "musicas" : "playlists") : setScreen("tocando"));

  const active = p.here || p.device !== null;
  const playIcon = <Icon name={p.playing ? "pause" : "play"} />;
  const playLabel = p.playing ? "Pausar" : "Tocar";
  const where = p.device ? `Em ${p.device.name}` : playlist && (!p.context || p.context === playlist.uri) ? playlist.name : "Spotify";

  return (
    <div className={`toc ${p.playing ? "tocando" : ""}`}>
      <div className="toc-in">
        <div className="toc-visor">
          {!ready ? (
            <Setup p={p} />
          ) : (
            <>
              <div className="toc-status">
                <Icon name={p.playing ? "play" : "pause"} />
                <span className="onde">{view === "playlists" ? "Suas playlists" : view === "musicas" ? (playlist?.name ?? "") : where}</span>
                {p.shuffle && active && <Icon name="shuffle" />}
                <a className="spot" href={openUrl(p.track?.uri ?? playlist?.uri)} target="_blank" rel="noreferrer" aria-label="Abrir no Spotify" title="Abrir no Spotify">
                  <SpotifyLogo />
                </a>
              </div>
              {view !== "tocando" ? (
                rows ? (
                  <List rows={rows} sel={sel} onPick={(i) => rows[i].act()} />
                ) : (
                  <div className="toc-aviso">
                    <p role="status">{loadError || "Carregando..."}</p>
                  </div>
                )
              ) : p.track && active ? (
                <>
                  <div className="toc-agora">
                    {p.track.cover && <img className="toc-capa" src={p.track.cover} alt="" draggable={false} />}
                    <div className="toc-info">
                      <Marquee text={p.track.name} />
                      <div className="toc-art">{p.track.artists}</div>
                      {p.device && p.canPlayHere && (
                        <button className="toc-aqui" onClick={() => void spotify.bringHere()}>
                          Tocar aqui
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="toc-eq" aria-hidden="true">
                    {EQ.map((s, i) => (
                      <i key={i} style={s} />
                    ))}
                  </div>
                  <Progress p={p} />
                </>
              ) : (
                <div className="toc-aviso">
                  <p>{playlist ? playlist.name : "Nenhuma playlist escolhida."}</p>
                  {playlist ? (
                    <button onClick={toggle}>Tocar</button>
                  ) : (
                    <button onClick={() => go("playlists")}>Escolher playlist</button>
                  )}
                </div>
              )}
            </>
          )}
          {(p.error || showVolume) && (
            <div className="toc-barra" role="status">
              {p.error ? (
                p.error
              ) : p.hasVolume ? (
                <>
                  <Icon name="sound" />
                  <i style={pct(p.volume)} />
                </>
              ) : (
                "Mude o volume pelos botões do aparelho."
              )}
            </div>
          )}
        </div>

        <Wheel onStep={step}>
          <button className="n" disabled={!ready} onClick={toggleList}>
            {view === "tocando" ? "LISTA" : "VOLTAR"}
          </button>
          <button className="o" disabled={!active} onClick={() => void spotify.previous()} aria-label="Anterior">
            <Icon name="previous" />
          </button>
          <button className="l" disabled={!active} onClick={() => void spotify.next()} aria-label="Próxima">
            <Icon name="next" />
          </button>
          <button className={`s ${p.shuffle ? "on" : ""}`} disabled={!active} aria-pressed={p.shuffle} onClick={() => void spotify.shuffle()} aria-label="Aleatório">
            <Icon name="shuffle" />
          </button>
          <button className="meio" disabled={!ready || (view !== "tocando" && !rows)} onClick={() => (rows ? rows[sel]?.act() : toggle())} aria-label={rows ? "Escolher" : playLabel}>
            {view !== "tocando" ? "OK" : playIcon}
          </button>
        </Wheel>

        <div className="toc-botoes">
          <button disabled={!active} onClick={() => void spotify.previous()} aria-label="Anterior">
            <Icon name="previous" />
          </button>
          <button className="b-play" disabled={!ready} onClick={toggle} aria-label={playLabel}>
            {playIcon}
          </button>
          <button disabled={!active} onClick={() => void spotify.next()} aria-label="Próxima">
            <Icon name="next" />
          </button>
          <button className={`b-lista ${view === "tocando" ? "" : "on"}`} disabled={!ready} aria-pressed={view !== "tocando"} onClick={toggleList} aria-label="Lista de músicas">
            <Icon name="list" />
          </button>
          <input className="vol" type="range" min={0} max={100} value={p.volume} disabled={!ready || !p.hasVolume} style={pct(p.volume)} onChange={(e) => changeVolume(Number(e.target.value))} aria-label="Volume" />
        </div>
      </div>
    </div>
  );
}

/** O visor antes de ter uma conta ligada. */
function Setup({ p }: { p: Player }) {
  if (p.phase === "abrindo")
    return (
      <div className="toc-aviso">
        <p>Ligando...</p>
      </div>
    );
  if (p.phase === "sem-app")
    return (
      <div className="toc-aviso toc-fixo">
        <p>Falta o BOARD_SPOTIFY_CLIENT_ID no .env. O passo a passo está no README.</p>
      </div>
    );
  if (p.localLogin && !local())
    return (
      <div className="toc-aviso toc-fixo">
        <p>Ligue a conta do Spotify no computador onde o quadro roda.</p>
      </div>
    );
  return (
    <div className="toc-aviso">
      <p>Falta ligar a sua conta.</p>
      <button onClick={() => void spotify.login()}>Conectar Spotify</button>
    </div>
  );
}
