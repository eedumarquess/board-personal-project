// Contas do card Evolução. Hábito é diário (ADR 0015): todo dia desde o cadastro conta.
// Hoje só entra na conta depois de marcado, porque o dia ainda não acabou.
import { addDays, daysBetween } from "./logic";
import type { TrackedHabit } from "./types";

type History = Pick<TrackedHabit, "id" | "name" | "since" | "days">;

export interface Rate {
  done: number;
  total: number;
  pct: number;
}

/** De todos os dias que contam entre `from` e `to`, quantos foram marcados. null se nenhum conta. */
export function rate(habits: History[], from: string, to: string, today: string): Rate | null {
  let done = 0;
  let total = 0;
  for (const h of habits) {
    const start = h.since > from ? h.since : from;
    const end = to < today ? to : today;
    if (start > end) continue;
    const marked = h.days.filter((d) => d >= start && d <= end).length;
    const pending = end === today && !h.days.includes(today) ? 1 : 0;
    done += marked;
    total += daysBetween(start, end) + 1 - pending;
  }
  return total > 0 ? { done, total, pct: Math.round((done / total) * 100) } : null;
}

export function mondayOf(day: string): string {
  return addDays(day, -((new Date(day + "T00:00:00Z").getUTCDay() + 6) % 7));
}

/** Consistência das últimas `n` semanas (segunda a domingo); as sem nada para contar ficam de fora. */
export function weekly(habits: History[], today: string, n = 12): (Rate & { monday: string })[] {
  const last = mondayOf(today);
  return Array.from({ length: n }, (_, i) => addDays(last, (i - n + 1) * 7)).flatMap((monday) => {
    const r = rate(habits, monday, addDays(monday, 6), today);
    return r ? [{ monday, ...r }] : [];
  });
}

export interface HeatDay {
  day: string;
  done: number;
  total: number;
  /** 0 = nada, 1 = até metade, 2 = mais da metade, 3 = tudo. */
  level: 0 | 1 | 2 | 3;
}

/** Uma coluna por semana, de segunda a domingo. null = ainda não tinha hábito, ou o dia não chegou. */
export function heat(habits: History[], today: string, weeks: number): { monday: string; days: (HeatDay | null)[] }[] {
  const sets = habits.map((h) => ({ since: h.since, days: new Set(h.days) }));
  const last = mondayOf(today);
  return Array.from({ length: weeks }, (_, i) => {
    const monday = addDays(last, (i - weeks + 1) * 7);
    const days = Array.from({ length: 7 }, (_, n) => {
      const day = addDays(monday, n);
      const active = sets.filter((h) => h.since <= day);
      if (day > today || !active.length) return null;
      const done = active.filter((h) => h.days.has(day)).length;
      const share = done / active.length;
      return { day, done, total: active.length, level: share === 0 ? 0 : share <= 0.5 ? 1 : share < 1 ? 2 : 3 } as HeatDay;
    });
    return { monday, days };
  });
}

/** Cada hábito nos últimos 30 dias contra os 30 anteriores (`before` só com 7 dias ou mais para comparar). */
export function monthly(habits: History[], today: string) {
  return habits.map((h) => {
    const before = rate([h], addDays(today, -59), addDays(today, -30), today);
    return { id: h.id, name: h.name, now: rate([h], addDays(today, -29), today, today), before: before && before.total >= 7 ? before : null };
  });
}
