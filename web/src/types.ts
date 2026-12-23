// Formas devolvidas pela API (ver api/internal/board).

export type CardType = "missoes" | "prazos" | "nota" | "foto" | "estudo" | "ingles" | "foco" | "agentes" | "habitos" | "evolucao" | "tocador";

export interface Card {
  id: string;
  type: CardType;
  x: number;
  y: number;
  w: number;
  h: number;
  z: number;
  r: number;
  color: string;
  title: string;
  pinned: boolean;
  content: Record<string, unknown>;
  version: number;
}

export type TaskStatus = "aberta" | "feita" | "descartada";

export interface Task {
  id: string;
  title: string;
  due: string | null;
  status: TaskStatus;
  doneAt: string | null;
  version: number;
}

export interface StudyDay {
  week: string;
  title: string;
  date: string;
  isToday: boolean;
  objective: string;
  items: { text: string; done: boolean; kind?: "leitura" }[];
  reading: string;
  english: string;
}

export interface Habit {
  days: string[];
  streak: number;
  doneToday: boolean;
}

/** Hábito cadastrado no card Hábitos. */
export interface TrackedHabit extends Habit {
  id: string;
  name: string;
  /** Primeiro dia que conta. Em `days` vêm as últimas 26 semanas. */
  since: string;
}

export interface Activity {
  id: string;
  actor: string;
  text: string;
  at: string;
  /** Ação de agente que ainda dá para desfazer pelo quadro. */
  undoable: boolean;
}

/** Pedido de agente para uma ação destrutiva, à espera do Eduardo. */
export interface AgentRequest {
  id: string;
  actor: string;
  kind: "mudar_prazo" | "descartar";
  taskId: string;
  taskTitle: string;
  due: string | null;
  reason: string;
  status: "pendente" | "aprovado" | "negado";
  createdAt: string;
  version: number;
}

/** Um tipo de card, como descrito em api/internal/board/cards/. */
export interface CardTypeDef {
  type: CardType;
  name: string;
  w: number;
  h: number;
  color: string;
}

export interface BoardState {
  cardTypes: CardTypeDef[]; // na ordem do menu
  today: string;
  locked: boolean;
  xp: number;
  level: number;
  cards: Card[];
  tasks: Task[];
  english: Habit;
  studied: Habit;
  habits: TrackedHabit[];
  study: StudyDay | null;
  prefs: Record<string, string>; // estado de tela salvo no banco
  activity: Activity[];
  requests: AgentRequest[];
  notebooks: Notebook[];
  studyMinutes: number;
  photos: string[];
}

/** Um caderno do cabeçalho; o primeiro é o Diário. */
export interface Notebook {
  id: string;
  name: string;
  color: string;
}

/** Uma página de um caderno. `version` 0 é um dia ainda sem página. */
export interface NotebookPage {
  day: string;
  content: string;
  version: number;
}

export interface PageDay {
  day: string;
  preview: string;
}

export interface Camera {
  x: number;
  y: number;
  z: number;
}

export type NewCard = Pick<Card, "type"> & Partial<Pick<Card, "x" | "y" | "w" | "h" | "r" | "color" | "title" | "content">>;
