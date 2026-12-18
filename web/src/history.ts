// Desfazer/refazer no cliente. O servidor não apaga nada (event sourcing): desfazer manda o
// comando que compensa (reabrir, restaurar, mover de volta...), que vira um evento novo.

export interface Step {
  label: string;
  undo: () => Promise<void>;
  redo: () => Promise<void>;
}

export class History {
  private past: Step[] = [];
  private future: Step[] = [];
  private readonly limit: number;

  constructor(limit = 80) {
    this.limit = limit;
  }

  get canUndo() {
    return this.past.length > 0;
  }

  get canRedo() {
    return this.future.length > 0;
  }

  push(step: Step) {
    this.past.push(step);
    if (this.past.length > this.limit) this.past.shift();
    this.future = [];
  }

  /** Se o comando falhar, o passo sai da pilha: o estado mudou por fora e não dá para repetir. */
  async undo(): Promise<Step | null> {
    const step = this.past.pop();
    if (!step) return null;
    await step.undo();
    this.future.push(step);
    return step;
  }

  async redo(): Promise<Step | null> {
    const step = this.future.pop();
    if (!step) return null;
    await step.redo();
    this.past.push(step);
    return step;
  }
}
