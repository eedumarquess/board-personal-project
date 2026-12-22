// Formas devolvidas pela API (ver api/internal/board).

export type CardType = "missoes" | "prazos" | "nota" | "foto" | "estudo" | "ingles" | "foco" | "agentes";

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

export interface BoardState {
  today: string;
  locked: boolean;
  xp: number;
  level: number;
  cards: Card[];
  tasks: Task[];
  english: Habit;
  studied: Habit;
  study: StudyDay | null;
  studySync: { enabled: boolean; pending: number; errors: number };
  activity: Activity[];
  requests: AgentRequest[];
  studyMinutes: number;
  photos: string[];
}

export interface Camera {
  x: number;
  y: number;
  z: number;
}

export type NewCard = Pick<Card, "type"> & Partial<Pick<Card, "x" | "y" | "w" | "h" | "r" | "color" | "title" | "content">>;
