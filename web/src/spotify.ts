// O tocador do quadro: um só por página, mesmo com vários cards. Toca aqui pelo Web Playback SDK
// e, quando a música está em outro aparelho, vira controle remoto pela Web API (ADR 0017).
import { useEffect, useSyncExternalStore } from "react";

export interface Track {
  uri: string;
  name: string;
  artists: string;
  cover: string | null;
  duration: number; // ms
}

export interface Playlist {
  id: string;
  uri: string;
  name: string;
}

export interface Player {
  /** abrindo; sem-app: falta o client ID; sem-conta: falta o login. */
  phase: "abrindo" | "sem-app" | "sem-conta" | "pronto";
  /** O login só funciona na máquina onde o quadro roda. */
  localLogin: boolean;
  /** Este navegador consegue tocar. */
  canPlayHere: boolean;
  /** A música está saindo deste navegador. */
  here: boolean;
  /** Outro aparelho que está com a música. */
  device: { id: string; name: string } | null;
  playing: boolean;
  track: Track | null;
  context: string | null; // uri da playlist ou do álbum
  pos: number; // ms, medido em `at`
  at: number;
  shuffle: boolean;
  volume: number; // 0 a 100
  hasVolume: boolean;
  error: string | null;
}

// ---------------------------------------------------------------- formatos do Spotify

interface Image {
  url: string;
  width?: number | null;
}

interface SdkState {
  context: { uri: string | null } | null;
  paused: boolean;
  position: number;
  duration: number;
  shuffle: boolean;
  track_window: { current_track: { uri: string; name: string; artists: { name: string }[]; album: { images: Image[] } } | null };
}

interface SdkPlayer {
  connect(): Promise<boolean>;
  disconnect(): void;
  addListener(event: string, cb: (arg: never) => void): boolean;
  togglePlay(): Promise<void>;
  nextTrack(): Promise<void>;
  previousTrack(): Promise<void>;
  seek(ms: number): Promise<void>;
  setVolume(v: number): Promise<void>;
  activateElement(): Promise<void>;
}

interface RemoteItem {
  uri: string;
  name: string;
  duration_ms: number;
  artists?: { name: string }[];
  album?: { images: Image[] };
  images?: Image[]; // podcast
  show?: { name: string };
}

export interface RemoteState {
  device: { id: string | null; name: string; volume_percent: number | null; supports_volume?: boolean };
  is_playing: boolean;
  progress_ms: number | null;
  shuffle_state: boolean;
  context: { uri: string } | null;
  item: RemoteItem | null;
}

declare global {
  interface Window {
    onSpotifyWebPlaybackSDKReady?: () => void;
    Spotify?: {
      Player: new (o: { name: string; volume: number; enableMediaSession: boolean; getOAuthToken: (cb: (token: string) => void) => void }) => SdkPlayer;
    };
  }
}

// ---------------------------------------------------------------- lógica pura (testada)

/** A menor capa que ainda fica nítida; sem tamanhos informados, a primeira. */
export function pickCover(images: Image[] | undefined, min = 300): string | null {
  if (!images?.length) return null;
  const big = images.filter((i) => (i.width ?? 0) >= min).sort((a, b) => a.width! - b.width!);
  return (big[0] ?? images[0]).url;
}

const names = (list: { name: string }[] | undefined) => (list ?? []).map((a) => a.name).join(", ");

export function fromSdk(s: SdkState, now: number): Partial<Player> {
  const t = s.track_window.current_track;
  return {
    here: true,
    device: null,
    playing: !s.paused,
    track: t && { uri: t.uri, name: t.name, artists: names(t.artists), cover: pickCover(t.album.images), duration: s.duration },
    context: s.context?.uri ?? null,
    pos: s.position,
    at: now,
    shuffle: s.shuffle,
  };
}

const IDLE: Partial<Player> = { here: false, device: null, playing: false };

/**
 * O que a tela mostra quando a música não está aqui. Um aparelho parado só conta se já era ele que
 * estávamos controlando: senão o play do quadro ligaria o celular em vez de tocar aqui.
 */
export function fromRemote(s: RemoteState | null, was: Player, now: number): Partial<Player> {
  if (!s?.device.id || !s.item) return IDLE;
  if (!s.is_playing && was.canPlayHere && was.device?.id !== s.device.id) return IDLE;
  const i = s.item;
  return {
    here: false,
    device: { id: s.device.id, name: s.device.name },
    playing: s.is_playing,
    track: { uri: i.uri, name: i.name, artists: names(i.artists) || (i.show?.name ?? ""), cover: pickCover(i.album?.images ?? i.images), duration: i.duration_ms },
    context: s.context?.uri ?? null,
    pos: s.progress_ms ?? 0,
    at: now,
    shuffle: s.shuffle_state,
    volume: s.device.volume_percent ?? was.volume,
    hasVolume: s.device.supports_volume ?? true,
  };
}

/** Onde a música está agora, sem perguntar ao Spotify a cada segundo. */
export const positionAt = (p: Pick<Player, "playing" | "pos" | "at" | "track">, now: number) =>
  Math.min(p.track?.duration ?? 0, Math.max(0, p.pos + (p.playing ? now - p.at : 0)));

/** spotify:track:ID vira o endereço que abre no Spotify. */
export function openUrl(uri: string | null | undefined): string {
  const m = /^spotify:(track|episode|playlist|album|artist|show):(\w+)$/.exec(uri ?? "");
  return m ? `https://open.spotify.com/${m[1]}/${m[2]}` : "https://open.spotify.com";
}

export function explain(status: number, reason = ""): string {
  if (reason === "PREMIUM_REQUIRED") return "O Spotify só deixa controlar a música com Premium.";
  if (reason === "NO_ACTIVE_DEVICE" || status === 404) return "Nenhum aparelho com o Spotify aberto.";
  if (status === 403) return "O Spotify não deixou fazer isso agora.";
  if (status === 429) return "Muitos pedidos ao Spotify. Espere um pouco.";
  if (status === 0) return "Sem conexão com o Spotify.";
  return "O Spotify não respondeu. Tente de novo.";
}

// ---------------------------------------------------------------- o tocador

class SpotifyError extends Error {
  readonly status: number;
  constructor(status: number, reason?: string) {
    super(explain(status, reason));
    this.status = status;
  }
}

const API = "https://api.spotify.com/v1";
// no iPhone e no iPad o volume é só pelos botões do aparelho
const isIOS = () => /iP(hone|ad|od)/.test(navigator.userAgent) || (/Mac/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);

let sdk: Promise<void> | null = null;
function loadSdk(): Promise<void> {
  sdk ??= new Promise((resolve, reject) => {
    window.onSpotifyWebPlaybackSDKReady = resolve;
    const s = document.createElement("script");
    s.src = "https://sdk.scdn.co/spotify-player.js";
    s.onerror = () => {
      sdk = null;
      s.remove();
      reject(new Error("sdk"));
    };
    document.head.append(s);
  });
  return sdk;
}

function createPlayer() {
  let state: Player = {
    phase: "abrindo", localLogin: false, canPlayHere: false, here: false, device: null, playing: false, track: null, context: null,
    pos: 0, at: 0, shuffle: false, volume: 60, hasVolume: true, error: null,
  };
  const listeners = new Set<() => void>();
  const set = (p: Partial<Player>) => {
    state = { ...state, ...p };
    for (const l of listeners) l();
  };

  let users = 0;
  let live = false;
  let player: SdkPlayer | null = null;
  let deviceId: string | null = null;
  let localVolume = 60;
  let access: { token: string; until: number } | null = null;
  let asking: Promise<string> | null = null;
  let poll = 0;
  let quietUntil = 0;
  let errorTimer = 0;
  let volumeTimer = 0;
  const tracks = new Map<string, Track[]>();

  const fail = (err: unknown) => {
    set({ error: err instanceof Error ? err.message : explain(-1) });
    clearTimeout(errorTimer);
    errorTimer = window.setTimeout(() => set({ error: null }), 5000);
  };

  // ------------------------------------------------------------ conversa com o quadro e com o Spotify

  async function board<T>(method: "GET" | "POST", path: string, body: unknown = {}): Promise<T> {
    let res: Response;
    try {
      const post = { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
      res = await fetch(`/api/spotify${path}`, method === "POST" ? post : undefined);
    } catch {
      throw new Error("Sem conexão com a API.");
    }
    if (res.status === 401) {
      disconnect();
      set({ phase: "sem-conta" });
    }
    const data = (res.status === 204 ? {} : await res.json().catch(() => ({}))) as T & { erro?: string };
    if (!res.ok) throw new Error(data.erro || `Erro ${res.status}`);
    return data;
  }

  function token(): Promise<string> {
    if (access && access.until > Date.now()) return Promise.resolve(access.token);
    asking ??= board<{ token: string; vence: string }>("POST", "/token")
      .then((t) => {
        access = { token: t.token, until: Date.parse(t.vence) - 60_000 };
        return t.token;
      })
      .finally(() => (asking = null));
    return asking;
  }

  async function call<T>(method: "GET" | "PUT" | "POST", path: string, body?: unknown, retry = true): Promise<T | null> {
    const headers: Record<string, string> = { Authorization: `Bearer ${await token()}` };
    const init: RequestInit = { method, headers };
    if (body) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    let res: Response;
    try {
      res = await fetch(API + path, init);
    } catch {
      throw new SpotifyError(0);
    }
    if (res.status === 401 && retry) {
      access = null;
      return call(method, path, body, false);
    }
    if (res.status === 429) quietUntil = Date.now() + (Number(res.headers.get("Retry-After")) || 30) * 1000;
    const text = await res.text();
    let data: unknown = null;
    try {
      data = text ? JSON.parse(text) : null; // alguns comandos respondem 200 com texto solto
    } catch {
      /* sem corpo útil */
    }
    if (!res.ok) throw new SpotifyError(res.status, (data as { error?: { reason?: string } } | null)?.error?.reason);
    return data as T | null;
  }

  // ------------------------------------------------------------ o que está tocando

  /** Pergunta ao Spotify o que toca em outro aparelho. Tocando aqui, o SDK avisa sozinho. */
  async function look() {
    if (!live || state.here || Date.now() < quietUntil) return;
    const s = await call<RemoteState>("GET", "/me/player?additional_types=track,episode").catch(() => undefined);
    // no meio do pedido a música pode ter vindo para cá
    if (s === undefined || !live || state.here || (deviceId && s?.device.id === deviceId)) return;
    const next = fromRemote(s, state, Date.now());
    set(next.device ? next : { ...next, volume: localVolume, hasVolume: !isIOS() });
  }

  function schedule() {
    clearTimeout(poll);
    if (!live) return;
    poll = window.setTimeout(
      async () => {
        if (!document.hidden) await look();
        schedule();
      },
      state.device && state.playing ? 8_000 : 30_000,
    );
  }
  const soon = () => {
    clearTimeout(poll);
    poll = window.setTimeout(() => void look().then(schedule), 700);
  };
  const onVisible = () => {
    if (!document.hidden) soon();
  };

  async function connect() {
    live = true;
    set({ phase: "pronto" });
    document.addEventListener("visibilitychange", onVisible);
    void look().then(schedule);
    // sem HTTPS (ou localhost) o navegador não libera o áudio protegido: sobra o controle remoto
    if (!window.isSecureContext) return;
    try {
      await loadSdk();
    } catch {
      return fail(new Error("Não consegui carregar o tocador do Spotify."));
    }
    if (!live || player || !window.Spotify) return;
    const p = new window.Spotify.Player({
      name: "Quadro",
      volume: localVolume / 100,
      enableMediaSession: true,
      getOAuthToken: (cb) => void token().then(cb).catch(fail),
    });
    player = p;
    p.addListener("ready", ({ device_id }: { device_id: string }) => {
      deviceId = device_id;
      set({ canPlayHere: true, ...(state.device ? {} : { hasVolume: !isIOS() }) });
    });
    p.addListener("not_ready", () => {
      deviceId = null;
      set({ canPlayHere: false, ...(state.here ? IDLE : {}) });
    });
    p.addListener("player_state_changed", (s: SdkState | null) => {
      if (player !== p) return;
      if (s) return set({ ...fromSdk(s, Date.now()), volume: localVolume, hasVolume: !isIOS() });
      if (state.here) set(IDLE); // foi para outro aparelho
      soon();
    });
    p.addListener("autoplay_failed", () => fail(new Error("O navegador segurou o som. Aperte o play.")));
    p.addListener("initialization_error", () => set({ canPlayHere: false }));
    p.addListener("account_error", () => fail(new SpotifyError(403, "PREMIUM_REQUIRED")));
    p.addListener("authentication_error", () => {
      access = null;
      fail(new Error("O Spotify recusou o acesso. Ligue a conta de novo."));
    });
    p.addListener("playback_error", () => fail(new Error("Não deu para tocar essa música.")));
    void p.connect();
  }

  function disconnect() {
    live = false;
    clearTimeout(poll);
    document.removeEventListener("visibilitychange", onVisible);
    player?.disconnect();
    player = null;
    deviceId = null;
    access = null;
    tracks.clear();
    set({ ...IDLE, track: null, context: null, canPlayHere: false });
  }

  async function open() {
    try {
      const s = await board<{ configurado: boolean; ligado: boolean; so_local: boolean }>("GET", "");
      if (!users) return;
      set({ localLogin: s.so_local });
      if (!s.configurado) set({ phase: "sem-app" });
      else if (!s.ligado) set({ phase: "sem-conta" });
      else if (!live) await connect();
    } catch (err) {
      fail(err);
      setTimeout(() => users && state.phase === "abrindo" && void open(), 10_000);
    }
  }

  // ------------------------------------------------------------ comandos

  /** Roda um comando; se falhar, explica no visor. Controlando outro aparelho, confere logo depois. */
  const run = async (fn: () => Promise<unknown> | undefined) => {
    // precisa acontecer dentro do clique, senão o navegador do celular bloqueia o som
    void player?.activateElement().catch(() => {});
    try {
      await fn();
    } catch (err) {
      fail(err);
    }
    if (!state.here) soon();
  };

  async function start(body: Record<string, unknown> | null) {
    const target = state.device?.id ?? deviceId;
    if (!target) throw new Error(state.canPlayHere ? explain(404) : "Abra o Spotify em algum aparelho: este navegador não toca sozinho.");
    const go = () =>
      body
        ? call("PUT", `/me/player/play?device_id=${encodeURIComponent(target)}`, body)
        : call("PUT", "/me/player", { device_ids: [target], play: true });
    try {
      await go();
    } catch (err) {
      // o Spotify leva um instante para conhecer um navegador recém-aberto
      if (!(err instanceof SpotifyError && err.status === 404 && target === deviceId)) throw err;
      await new Promise((r) => setTimeout(r, 1500));
      await go();
    }
  }

  return {
    get: () => state,
    subscribe(l: () => void) {
      listeners.add(l);
      return () => void listeners.delete(l);
    },

    /** Cada card aberto segura o tocador; sem nenhum, a música daqui para. */
    hold(volume: number) {
      users++;
      if (users === 1 && !live) {
        localVolume = volume;
        set({ volume });
        void open();
      }
      return () => {
        users--;
        setTimeout(() => {
          if (!users && live) disconnect();
        }, 500);
      };
    },

    async login() {
      try {
        const { url } = await board<{ url: string }>("POST", "/entrar", { volta: location.href });
        location.assign(url);
      } catch (err) {
        fail(err);
      }
    },
    async logout() {
      try {
        await board("POST", "/sair");
        disconnect();
        set({ phase: "sem-conta" });
      } catch (err) {
        fail(err);
      }
    },

    /** Play e pausa. Sem nada tocando, começa a playlist do card. */
    toggle: (playlist: Playlist | null) =>
      run(() => {
        if (state.here) return player?.togglePlay();
        if (state.device) {
          const { playing } = state;
          set({ pos: positionAt(state, Date.now()), at: Date.now(), playing: !playing });
          return call("PUT", `/me/player/${playing ? "pause" : "play"}`);
        }
        return start(playlist && { context_uri: playlist.uri });
      }),
    playTrack: (playlist: Playlist, uri: string) => run(() => start({ context_uri: playlist.uri, offset: { uri } })),
    playList: (playlist: Playlist) => run(() => start({ context_uri: playlist.uri })),
    /** Traz para este navegador a música que está em outro aparelho. */
    bringHere: () =>
      run(async () => {
        if (!deviceId) throw new Error("Este navegador não toca sozinho.");
        await call("PUT", "/me/player", { device_ids: [deviceId], play: true });
      }),
    next: () => run(() => (state.here ? player?.nextTrack() : state.device ? call("POST", "/me/player/next") : undefined)),
    previous: () =>
      run(() => {
        const back = positionAt(state, Date.now()) > 4000; // no meio da música, volta ao começo dela
        if (state.here) return back ? player?.seek(0) : player?.previousTrack();
        if (!state.device) return;
        return back ? call("PUT", "/me/player/seek?position_ms=0") : call("POST", "/me/player/previous");
      }),
    seek: (ms: number) =>
      run(() => {
        if (!state.here && !state.device) return;
        set({ pos: ms, at: Date.now() });
        return state.here ? player?.seek(ms) : call("PUT", `/me/player/seek?position_ms=${Math.round(ms)}`);
      }),
    shuffle: () =>
      run(() => {
        if (!state.here && !state.device) return;
        const on = !state.shuffle;
        set({ shuffle: on });
        return call("PUT", `/me/player/shuffle?state=${on}`);
      }),
    setVolume(v: number) {
      const volume = Math.round(Math.max(0, Math.min(100, v)));
      if (!state.hasVolume) return;
      set({ volume });
      if (!state.device) {
        localVolume = volume;
        void player?.setVolume(volume / 100);
        return;
      }
      clearTimeout(volumeTimer);
      volumeTimer = window.setTimeout(() => void call("PUT", `/me/player/volume?volume_percent=${volume}`).catch(fail), 250);
    },

    async playlists(): Promise<Playlist[]> {
      const out: Playlist[] = [];
      for (let offset = 0; offset < 200; offset += 50) {
        const page = await call<{ next: string | null; items: (Playlist | null)[] }>("GET", `/me/playlists?limit=50&offset=${offset}`);
        for (const p of page?.items ?? []) if (p) out.push({ id: p.id, uri: p.uri, name: p.name });
        if (!page?.next) break;
      }
      return out;
    },
    /** As músicas de uma playlist (até 500), guardadas enquanto a página estiver aberta. */
    async tracks(id: string): Promise<Track[]> {
      const cached = tracks.get(id);
      if (cached) return cached;
      const out: Track[] = [];
      const fields = encodeURIComponent("next,items(is_local,item(uri,name,duration_ms,artists(name),show(name)))");
      for (let offset = 0; offset < 500; offset += 100) {
        const page = await call<{ next: string | null; items: { is_local?: boolean; item: RemoteItem | null }[] }>(
          "GET",
          `/playlists/${encodeURIComponent(id)}/items?limit=100&offset=${offset}&fields=${fields}`,
        );
        for (const { item, is_local } of page?.items ?? [])
          if (item && !is_local) out.push({ uri: item.uri, name: item.name, artists: names(item.artists), cover: null, duration: item.duration_ms });
        if (!page?.next) break;
      }
      tracks.set(id, out);
      return out;
    },
  };
}

export const spotify = createPlayer();

export const usePlayer = () => useSyncExternalStore(spotify.subscribe, spotify.get);
/** Só o que os gatos precisam saber. */
export const usePlaying = () => useSyncExternalStore(spotify.subscribe, () => spotify.get().playing);
/** Mantém o tocador ligado enquanto houver um card na tela. */
export const useHoldPlayer = (volume: number) =>
  // o volume salvo só vale na abertura
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => spotify.hold(volume), []);
