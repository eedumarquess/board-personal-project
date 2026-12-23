import { useState } from "react";
import { PALETTES, paletteOf } from "./palettes";

/** Escolha da cor do card: uma aba por paleta, começando na da cor atual. */
export function ColorPicker({ color, onPick }: { color: string; onPick(color: string): void }) {
  const [palette, setPalette] = useState(() => paletteOf(color));
  return (
    <div className="cores">
      <div className="segmentos" role="group" aria-label="Paleta">
        {PALETTES.map((p) => (
          <button key={p.name} className={p === palette ? "on" : ""} aria-pressed={p === palette} onClick={() => setPalette(p)}>
            {p.name}
          </button>
        ))}
      </div>
      <div className="swatches">
        {palette.colors.map(([hex, name]) => (
          <button key={hex} className={color === hex ? "on" : ""} style={{ background: hex }} aria-label={`Cor ${name}`} aria-pressed={color === hex} title={name} onClick={() => onPick(hex)} />
        ))}
      </div>
    </div>
  );
}
