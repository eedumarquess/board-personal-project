import type { BodyProps } from "./Bodies";
import { heat, monthly, weekly } from "./evolution";
import { addDays, clamp } from "./logic";
import type { TrackedHabit } from "./types";

const VIEWS = [
  { id: "mapa", name: "Mapa" },
  { id: "semanas", name: "Semanas" },
  { id: "mes", name: "Mês" },
];
// um verde só, do claro ao escuro; o primeiro é "nada feito"
const LEVELS = ["#e9e5dc", "#7fc08d", "#3f9558", "#1c5a31"];
const MONTHS = ["jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"];

const ddmm = (day: string) => `${day.slice(8)}/${day.slice(5, 7)}`;
const month = (day: string) => MONTHS[Number(day.slice(5, 7)) - 1];

interface ChartProps {
  habits: TrackedHabit[];
  today: string;
  /** Largura útil do papel, em px do quadro. */
  width: number;
}

function Mapa({ habits, today, width }: ChartProps) {
  const left = 30;
  const weeks = clamp(Math.floor((width - left) / 18), 4, 26);
  const step = clamp(Math.floor((width - left) / weeks), 14, 28);
  const cols = heat(habits, today, weeks);
  const shown = cols.flatMap((c) => c.days).filter((d) => d !== null);
  const full = shown.filter((d) => d.level === 3).length;
  return (
    <>
      <svg
        viewBox={`0 0 ${Math.max(width, left + weeks * step)} ${20 + 7 * step}`}
        role="img"
        aria-label={`Mapa de calor das últimas ${weeks} semanas: ${full} de ${shown.length} dias com tudo feito`}
      >
        {cols.map((c, i) => {
          const changed = i > 0 && month(c.monday) !== month(cols[i - 1].monday);
          // o mês da primeira coluna só aparece se o seguinte não for bater nele
          const first = i === 0 && cols.slice(1, 3).every((n) => month(n.monday) === month(c.monday));
          return (
            (changed || first) && (
              <text key={c.monday} x={left + i * step} y={12}>
                {month(c.monday)}
              </text>
            )
          );
        })}
        {["seg", "qua", "sex", "dom"].map((d, i) => (
          <text key={d} x={0} y={20 + i * 2 * step + step / 2 + 4}>
            {d}
          </text>
        ))}
        {cols.flatMap((c, i) =>
          c.days.map((d, n) => {
            const day = addDays(c.monday, n);
            if (day > today) return null;
            // antes do primeiro hábito fica só o contorno da grade
            const look = d ? { fill: LEVELS[d.level] } : { fill: "none", stroke: "#e9e5dc" };
            return (
              <rect key={day} x={left + i * step} y={20 + n * step} width={step - 2} height={step - 2} {...look}>
                <title>{d ? `${ddmm(day)}: ${d.done} de ${d.total}` : `${ddmm(day)}: sem hábito cadastrado`}</title>
              </rect>
            );
          }),
        )}
      </svg>
      <div className="evo-chave" aria-hidden="true">
        nada
        {LEVELS.map((k) => (
          <i key={k} style={{ background: k }} />
        ))}
        tudo
      </div>
    </>
  );
}

function Semanas({ habits, today, width }: ChartProps) {
  const weeks = weekly(habits, today);
  const last = weeks.at(-1);
  if (!last) return <p>Marque o primeiro dia para começar a conta.</p>;
  const [h, left, right, top, bottom] = [150, 42, 50, 12, 24];
  const x = (i: number) => left + (weeks.length === 1 ? 0 : (i * (width - left - right)) / (weeks.length - 1));
  const y = (pct: number) => h - bottom - (pct * (h - top - bottom)) / 100;
  return (
    <>
      <p>{weeks.length === 1 ? "Quanto você marcou na semana. A linha começa na segunda semana." : "Quanto você marcou em cada semana"}</p>
      <svg viewBox={`0 0 ${width} ${h}`} role="img" aria-label={`Consistência por semana: ${weeks.map((w) => `${ddmm(w.monday)}, ${w.pct}%`).join("; ")}`}>
        {[0, 50, 100].map((v) => (
          <g key={v}>
            <line x1={left} x2={width - right} y1={y(v)} y2={y(v)} stroke="#e0dbd0" />
            <text x={left - 8} y={y(v) + 5} textAnchor="end">
              {v}%
            </text>
          </g>
        ))}
        <polyline points={weeks.map((w, i) => `${x(i)},${y(w.pct)}`).join(" ")} fill="none" stroke={LEVELS[2]} strokeWidth={3} />
        {weeks.map((w, i) => (
          <g key={w.monday}>
            <rect x={x(i) - 5} y={y(w.pct) - 5} width={10} height={10} fill={LEVELS[2]} stroke="#fff" strokeWidth={2} />
            <rect x={x(i) - 12} y={top} width={24} height={h - top - bottom} fill="transparent">
              <title>{`Semana de ${ddmm(w.monday)}: ${w.pct}% (${w.done} de ${w.total})`}</title>
            </rect>
          </g>
        ))}
        <text className="valor" x={x(weeks.length - 1) + 9} y={y(last.pct) + 6}>
          {last.pct}%
        </text>
        <text x={x(0)} y={h - 5} textAnchor={weeks.length === 1 ? "start" : "middle"}>
          {ddmm(weeks[0].monday)}
        </text>
        {weeks.length > 1 && (
          <text x={x(weeks.length - 1)} y={h - 5} textAnchor="middle">
            {ddmm(last.monday)}
          </text>
        )}
      </svg>
    </>
  );
}

function Mes({ habits, today }: ChartProps) {
  const rows = monthly(habits, today);
  return (
    <>
      <p>{rows.some((r) => r.before) ? "Barra: últimos 30 dias. Traço: os 30 antes." : "Últimos 30 dias. A comparação aparece com mais histórico."}</p>
      {rows.map(({ id, name, now, before }) => {
        const delta = now && before ? now.pct - before.pct : null;
        return (
          <div key={id} className="evo-mes" title={now ? `${name}: ${now.done} de ${now.total} dias${before ? `; antes, ${before.done} de ${before.total}` : ""}` : undefined}>
            <span>{name}</span>
            <div className="evo-barra" aria-hidden="true">
              <i style={{ width: `${now?.pct ?? 0}%` }} />
              {before && <u style={{ left: `${before.pct}%` }} />}
            </div>
            <b>{now ? `${now.pct}%` : "–"}</b>
            <small title={delta === null ? undefined : "Diferença em pontos para os 30 dias antes"}>
              {delta === null ? "" : `${delta > 0 ? "+" : delta < 0 ? "−" : ""}${Math.abs(delta)}`}
            </small>
          </div>
        );
      })}
    </>
  );
}

/** Três jeitos de ver o mesmo histórico dos hábitos da lista. */
export function Evolucao({ card, state, actions }: BodyProps) {
  if (!state.habits.length) return <p className="empty">Cadastre um hábito no card Hábitos e marque os dias. A evolução aparece aqui.</p>;
  const view = VIEWS.find((v) => v.id === card.content.view)?.id ?? "mapa";
  const chosen = state.habits.find((h) => h.id === card.content.habit);
  const show = (patch: Record<string, unknown>) =>
    void actions.setContent(card.id, { ...card.content, ...patch }, card.content, "mudar gráfico");
  const Chart = view === "semanas" ? Semanas : view === "mes" ? Mes : Mapa;
  return (
    <div className="evo">
      <div className="segmentos" role="group" aria-label="Gráfico">
        {VIEWS.map((v) => (
          <button key={v.id} className={v.id === view ? "on" : ""} aria-pressed={v.id === view} onClick={() => v.id !== view && show({ view: v.id })}>
            {v.name}
          </button>
        ))}
      </div>
      {view !== "mes" && (
        <select value={chosen?.id ?? ""} onChange={(e) => show({ habit: e.target.value })} aria-label="Hábito">
          <option value="">Todos os hábitos</option>
          {state.habits.map((h) => (
            <option key={h.id} value={h.id}>
              {h.name}
            </option>
          ))}
        </select>
      )}
      <div className="evo-papel">
        <Chart habits={view !== "mes" && chosen ? [chosen] : state.habits} today={state.today} width={card.w - 54} />
      </div>
    </div>
  );
}
