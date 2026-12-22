import { type CSSProperties, useMemo, useState } from "react";
import { bookGrid, eyeGrid, shadowGrid } from "./book";
import { gridUrl } from "./pixels";
import type { Notebook } from "./types";

export const COVERS = ["#33658a", "#8a3346", "#3f7d52", "#6a4f94", "#a9692f", "#43414f"];
export const MAX_NOTEBOOKS = 6; // o mesmo limite da API

function Book({ notebook, index, shadow, eye, onOpen }: { notebook: Notebook; index: number; shadow: string; eye: string; onOpen(): void }) {
  const art = useMemo(() => gridUrl(bookGrid(notebook.color)), [notebook.color]);
  return (
    <button className="caderno" style={{ "--espera": `${5 + index * 3.7}s` } as CSSProperties} onClick={onOpen} aria-label={`Abrir o caderno ${notebook.name}`} aria-haspopup="dialog">
      <span className="corpo">
        <img className="sombra" src={shadow} alt="" draggable={false} />
        <img src={art} alt="" draggable={false} />
        <img className="olho" src={eye} alt="" draggable={false} />
      </span>
      <b aria-hidden="true">{notebook.name}</b>
    </button>
  );
}

/** Os cadernos pendurados na borda de cima, metade para fora da tela, e a vaga para mais um. */
export function Shelf({ notebooks, adding, onOpen, onAdd }: { notebooks: Notebook[]; adding: boolean; onOpen(id: string): void; onAdd(anchor: DOMRect): void }) {
  const [shadow, eye] = useMemo(() => [gridUrl(shadowGrid()), gridUrl(eyeGrid())], []);
  return (
    <nav className="estante" aria-label="Cadernos">
      {notebooks.map((n, i) => (
        <Book key={n.id} notebook={n} index={i} shadow={shadow} eye={eye} onOpen={() => onOpen(n.id)} />
      ))}
      {notebooks.length < MAX_NOTEBOOKS && (
        <button className={`vaga ${adding ? "aberta" : ""}`} aria-label="Novo caderno" aria-expanded={adding} onClick={(e) => onAdd(e.currentTarget.getBoundingClientRect())}>
          +
        </button>
      )}
    </nav>
  );
}

/** Nome e cor da capa: serve para criar e para editar. */
export function NotebookForm(props: { name?: string; color: string; action: string; onSave(name: string, color: string): void }) {
  const [name, setName] = useState(props.name ?? "");
  const [color, setColor] = useState(props.color);
  return (
    <form
      className="caderno-form"
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim()) props.onSave(name.trim(), color);
      }}
    >
      <input autoFocus value={name} maxLength={24} placeholder="Nome do caderno" aria-label="Nome do caderno" onChange={(e) => setName(e.target.value)} />
      <div className="swatches">
        {COVERS.map((k) => (
          <button key={k} type="button" className={color === k ? "on" : ""} style={{ background: k }} aria-label={`Capa ${k}`} aria-pressed={color === k} onClick={() => setColor(k)} />
        ))}
      </div>
      <button className="go" disabled={!name.trim()}>
        {props.action}
      </button>
    </form>
  );
}

/** Excluir de vez: só libera depois de escrever o nome do caderno. */
export function DeleteNotebook({ name, pages, onDelete }: { name: string; pages: number; onDelete(): void }) {
  const [asking, setAsking] = useState(false);
  const [typed, setTyped] = useState("");
  const sure = typed.trim().toLowerCase() === name.toLowerCase();
  if (!asking) {
    return (
      <button className="excluir" onClick={() => setAsking(true)}>
        Excluir de vez
      </button>
    );
  }
  return (
    <form
      className="caderno-form"
      onSubmit={(e) => {
        e.preventDefault();
        if (sure) onDelete();
      }}
    >
      <p>
        {pages === 0 ? "O caderno some, sem volta." : `O caderno e ${pages === 1 ? "a página escrita" : `as ${pages} páginas escritas`} somem, sem volta.`} Para confirmar, escreva <b>{name}</b>.
      </p>
      <input autoFocus value={typed} maxLength={24} aria-label={`Escreva ${name} para confirmar`} onChange={(e) => setTyped(e.target.value)} />
      <div className="par">
        <button type="button" onClick={() => setAsking(false)}>
          Cancelar
        </button>
        <button className="perigo" disabled={!sure}>
          Excluir
        </button>
      </div>
    </form>
  );
}
