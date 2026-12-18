/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Nome na saudação do topo ("Bom dia, <nome>"). Vazio: só "Bom dia". */
  readonly VITE_NOME?: string;
  /** Gatos do mural: "Nome:#cor,Nome:#cor". Vazio: dois gatos padrão. */
  readonly VITE_GATOS?: string;
}
