import type { CSSProperties, ReactNode } from "react";
import { GRID } from "./logic";
import { GearIcon } from "./pixels";
import { newCardColor, type Theme, THEMES } from "./themes";
import type { CardType, CardTypeDef } from "./types";

interface Props {
  open: boolean;
  types: CardTypeDef[];
  theme: Theme;
  locked: boolean;
  cats: boolean;
  grid: boolean;
  canUndo: boolean;
  canRedo: boolean;
  onToggle(): void;
  onAdd(type: CardType): void;
  onUndo(): void;
  onRedo(): void;
  onArrange(): void;
  onLock(next: boolean): void;
  onCats(next: boolean): void;
  onGrid(next: boolean): void;
  onTheme(id: string): void;
}

/** Uma opção que liga e desliga, com o estado à vista. */
function Switch(props: { label: string; hint: string; on: boolean; onChange: (next: boolean) => void }) {
  return (
    <button className="opt" role="switch" aria-checked={props.on} onClick={() => props.onChange(!props.on)}>
      <span>
        {props.label}
        <small>{props.hint}</small>
      </span>
      <i className="switch" aria-hidden="true" />
    </button>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h3>{title}</h3>
      {children}
    </section>
  );
}

/** O botão Opções do topo e o painel com tudo que se faz no quadro. */
export function Config(p: Props) {
  return (
    <div className="config">
      <button className={p.open ? "on" : ""} onClick={p.onToggle} aria-expanded={p.open} aria-haspopup="dialog">
        <GearIcon />
        Opções
      </button>
      {p.open && (
        <div className="config-panel" role="dialog" aria-label="Opções do quadro">
          <Section title="Adicionar card">
            <div className="types">
              {p.types.map((t) => (
                <button key={t.type} onClick={() => p.onAdd(t.type)}>
                  <i style={{ "--k": newCardColor(p.theme, t) } as CSSProperties} />
                  {t.name}
                </button>
              ))}
            </div>
          </Section>
          <Section title="Organizar">
            <div className="pair">
              <button onClick={p.onUndo} disabled={!p.canUndo}>
                ↶ Desfazer<small>Ctrl+Z</small>
              </button>
              <button onClick={p.onRedo} disabled={!p.canRedo}>
                ↷ Refazer<small>Ctrl+Y</small>
              </button>
            </div>
            <button className="opt" onClick={p.onArrange} disabled={p.locked}>
              <span>
                Alinhar cards
                <small>{p.locked ? "Destrave os cards para alinhar" : "Arruma tudo lado a lado"}</small>
              </span>
            </button>
          </Section>
          <Section title="Estilo da página">
            <div className="temas">
              {THEMES.map((t) => (
                <button key={t.id} className={t === p.theme ? "on" : ""} aria-pressed={t === p.theme} onClick={() => p.onTheme(t.id)}>
                  <i style={{ background: t.background, borderColor: t.frame }} />
                  {t.name}
                </button>
              ))}
            </div>
            <small>Os cards novos nascem nas cores do estilo.</small>
          </Section>
          <Section title="Preferências">
            <Switch label="Encaixe na grade" hint={`Cards andam de ${GRID} em ${GRID}`} on={p.grid} onChange={p.onGrid} />
            <Switch label="Travar cards" hint="Nada sai do lugar sem querer" on={p.locked} onChange={p.onLock} />
            <Switch label="Gatos" hint="Passeando pelo mural" on={p.cats} onChange={p.onCats} />
          </Section>
        </div>
      )}
    </div>
  );
}
