import { ApiError } from "./api";
import type { NotebookPage } from "./types";

export type WriterStatus = "salvo" | "escrevendo" | "salvando" | "erro";

/** Junta o que está na tela com o que outra aba gravou, sem jogar fora nenhum dos dois. */
export function joinPages(mine: string, theirs: string): string {
  if (mine.startsWith(theirs)) return mine;
  if (theirs.startsWith(mine)) return theirs;
  return `${theirs}\n\n${mine}`;
}

/** O começo do texto numa linha só, para o índice. */
export const previewOf = (text: string) => text.slice(0, 120).split(/\s+/).filter(Boolean).join(" ");

/** Uma página aberta: grava sozinha quando a escrita para e tenta de novo se a API não responder. */
export class PageWriter {
  readonly day: string;
  text: string;
  status: WriterStatus = "salvo";
  error = "";
  private saved: string;
  private version: number;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private running: Promise<boolean> | null = null;
  private readonly save: (day: string, version: number, content: string) => Promise<NotebookPage>;
  private readonly onChange: () => void;

  constructor(page: NotebookPage, save: PageWriter["save"], onChange: () => void) {
    this.day = page.day;
    this.text = this.saved = page.content;
    this.version = page.version;
    this.save = save;
    this.onChange = onChange;
  }

  get dirty() {
    return this.text !== this.saved;
  }

  write(text: string) {
    this.text = text;
    this.schedule(800);
    this.set("escrevendo");
  }

  /** Troca pela página que está no servidor, se não há nada por gravar aqui. */
  sync(page: NotebookPage) {
    if (this.dirty || this.running || page.version <= this.version) return;
    this.text = this.saved = page.content;
    this.version = page.version;
    this.onChange();
  }

  /** Grava já o que falta. Devolve false se não deu. */
  flush(): Promise<boolean> {
    clearTimeout(this.timer);
    this.running ??= this.push().finally(() => {
      this.running = null;
    });
    return this.running;
  }

  private async push(): Promise<boolean> {
    while (this.dirty) {
      this.set("salvando");
      const sent = this.text;
      try {
        this.version = (await this.save(this.day, this.version, sent)).version;
        this.saved = sent;
      } catch (err) {
        if (err instanceof ApiError && err.status === 409 && err.atual) {
          const theirs = err.atual as NotebookPage;
          this.version = theirs.version;
          this.saved = theirs.content;
          this.text = joinPages(this.text, theirs.content);
          continue;
        }
        this.error = err instanceof Error ? err.message : "Algo deu errado.";
        this.schedule(5000);
        this.set("erro");
        return false;
      }
    }
    clearTimeout(this.timer);
    this.set("salvo");
    return true;
  }

  private schedule(ms: number) {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), ms);
  }

  private set(status: WriterStatus) {
    this.status = status;
    this.onChange();
  }
}
