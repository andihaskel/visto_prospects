import type { Config, Lead } from "./types";

export function answer(l: Lead, criterion: string) {
  const found = l.evidence.filter((f) => f.criterion === criterion);
  if (found.some((f) => f.status === "yes")) return "Sí";
  return found.length ? "No" : "Sin datos";
}

export function coverage(l: Lead, c: Config) {
  return c.criteria
    .filter((k) => answer(l, k.name) !== "Sin datos")
    .reduce((total, k) => total + k.weight, 0);
}

export type Kind = "ready" | "pending" | "nofit" | "approved" | "rejected";

// status says in words what a person can do with the brand.
export function status(l: Lead, c: Config): { kind: Kind; label: string } {
  if (l.decision === "rejected") return { kind: "rejected", label: "Descartada" };
  if (l.decision === "approved") return { kind: "approved", label: "Aprobada" };
  if (l.researching) return { kind: "pending", label: "Investigando…" };
  if (l.evidence.every((f) => f.criterion === "Descubrimiento"))
    return { kind: "pending", label: "Sin investigar" };
  const no = c.criteria
    .filter((k) => answer(l, k.name) === "No")
    .reduce((total, k) => total + k.weight, 0);
  if (no > 50) return { kind: "nofit", label: "No encaja" };
  const has = (name: string) => l.evidence.some((f) => f.criterion === name);
  const missing = [
    !l.fit && "perfil",
    !has("Validación social") && "validación social",
    c.style && !has("Estilo de marca") && "estilo",
  ].filter(Boolean);
  if (!missing.length) return { kind: "ready", label: "Lista para contactar" };
  return { kind: "pending", label: "Falta: " + missing.join(", ") };
}
