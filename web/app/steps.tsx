"use client";
import { useEffect, useState } from "react";

type Step = { id: number; at: string; message: string; detail: string };
export function Steps({ run, live }: { run: number; live: boolean }) {
  const [steps, set] = useState<Step[] | null>(null),
    [error, err] = useState("");
  useEffect(() => {
    const load = async () => {
      try {
        const r = await fetch("/api/runs/" + run + "/events", {
          cache: "no-store",
        });
        const body = await r.json();
        if (!r.ok) throw Error(body.error);
        set(body);
        err("");
      } catch (e) {
        err(e instanceof Error ? e.message : "Error de conexión");
      }
    };
    load();
    if (!live) return;
    const t = setInterval(load, 3000);
    return () => clearInterval(t);
  }, [run, live]);
  if (error) return <p role="alert">{error}</p>;
  if (!steps) return <p>Cargando…</p>;
  if (!steps.length)
    return <p>Esta ejecución no tiene pasos registrados.</p>;
  return (
    <ol style={{ margin: 0, padding: "12px 24px 16px 44px" }}>
      {steps.map((s) => (
        <li key={s.id} style={{ marginBottom: 8, fontSize: 13 }}>
          <small>{new Date(s.at).toLocaleTimeString("es-MX")}</small>{" "}
          {s.message}
          {s.detail && (
            <details>
              <summary>Ver detalle</summary>
              <pre
                style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
              >
                {s.detail}
              </pre>
            </details>
          )}
        </li>
      ))}
    </ol>
  );
}
