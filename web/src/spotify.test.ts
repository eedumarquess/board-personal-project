import { describe, expect, test } from "vitest";
import { stageOf } from "./logic";
import { explain, fromRemote, fromSdk, openUrl, pickCover, type Player, positionAt, type RemoteState } from "./spotify";

const parado: Player = {
  phase: "pronto", localLogin: true, canPlayHere: true, here: false, device: null, playing: false, track: null, context: null,
  pos: 0, at: 0, shuffle: false, volume: 60, hasVolume: true, error: null,
};
const celular: RemoteState = {
  device: { id: "cel", name: "iPhone", volume_percent: 30, supports_volume: false },
  is_playing: true,
  progress_ms: 5000,
  shuffle_state: true,
  context: { uri: "spotify:playlist:p1" },
  item: { uri: "spotify:track:t1", name: "Faixa", duration_ms: 200_000, artists: [{ name: "A" }, { name: "B" }], album: { images: [{ url: "capa" }] } },
};

test("capa: a menor que ainda fica nítida", () => {
  const imgs = [{ url: "g", width: 640 }, { url: "p", width: 64 }, { url: "m", width: 300 }];
  expect(pickCover(imgs)).toBe("m");
  expect(pickCover([{ url: "p", width: 64 }])).toBe("p");
  expect(pickCover([{ url: "x" }])).toBe("x");
  expect(pickCover([])).toBeNull();
});

test("estado do SDK vira o estado do card", () => {
  const s = {
    context: null, paused: false, position: 1000, duration: 9000, shuffle: false,
    track_window: { current_track: { uri: "spotify:track:x", name: "X", artists: [{ name: "A" }], album: { images: [] } } },
  };
  expect(fromSdk(s, 50)).toMatchObject({ here: true, device: null, playing: true, pos: 1000, at: 50, context: null, track: { name: "X", duration: 9000, cover: null } });
});

describe("música em outro aparelho", () => {
  test("tocando no celular", () => {
    expect(fromRemote(celular, parado, 10)).toMatchObject({
      here: false, playing: true, device: { id: "cel", name: "iPhone" }, volume: 30, hasVolume: false, shuffle: true, track: { artists: "A, B", duration: 200_000 },
    });
  });

  test("celular parado não rouba o play do quadro", () => {
    expect(fromRemote({ ...celular, is_playing: false }, parado, 10).device).toBeNull();
    // mas se era ele que controlávamos, ou se aqui não toca, ele continua valendo
    expect(fromRemote({ ...celular, is_playing: false }, { ...parado, device: { id: "cel", name: "iPhone" } }, 10).device?.id).toBe("cel");
    expect(fromRemote({ ...celular, is_playing: false }, { ...parado, canPlayHere: false }, 10).device?.id).toBe("cel");
  });

  test("nada tocando", () => {
    expect(fromRemote(null, parado, 10)).toMatchObject({ here: false, device: null, playing: false });
  });
});

test("posição anda com o relógio só enquanto toca, sem passar do fim", () => {
  const track = { uri: "", name: "", artists: "", cover: null, duration: 10_000 };
  expect(positionAt({ playing: true, pos: 1000, at: 0, track }, 2500)).toBe(3500);
  expect(positionAt({ playing: false, pos: 1000, at: 0, track }, 2500)).toBe(1000);
  expect(positionAt({ playing: true, pos: 9000, at: 0, track }, 60_000)).toBe(10_000);
  expect(positionAt({ playing: true, pos: 0, at: 0, track: null }, 5000)).toBe(0);
});

test("endereço para abrir no Spotify", () => {
  expect(openUrl("spotify:track:abc1")).toBe("https://open.spotify.com/track/abc1");
  expect(openUrl("spotify:local:algo")).toBe("https://open.spotify.com");
  expect(openUrl(null)).toBe("https://open.spotify.com");
});

test("erros viram frase", () => {
  expect(explain(403, "PREMIUM_REQUIRED")).toContain("Premium");
  expect(explain(404)).toContain("aparelho");
  expect(explain(500)).toContain("não respondeu");
});

test("gato só sobe no Tocador com música", () => {
  const cards = [{ id: "a", type: "nota" as const }, { id: "b", type: "tocador" as const }];
  expect(stageOf(cards, true)).toBe("b");
  expect(stageOf(cards, false)).toBeUndefined();
  expect(stageOf(cards.slice(0, 1), true)).toBeUndefined();
});
