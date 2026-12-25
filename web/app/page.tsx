"use client";
import { useEffect, useState } from "react";
import { status, Kind } from "./brand";
import { Card, Sheet } from "./brands";
import { AddBrands, NewCampaign } from "./forms";
import { Steps } from "./steps";
import type { Data, Draft, Post } from "./types";

const tabs = [
  "Campañas",
  "Marcas",
  "Contactos",
  "Mensajes",
  "Actividad",
] as const;
type Tab = (typeof tabs)[number];
const states: Record<string, string> = {
  queued: "En cola",
  running: "En curso",
  completed: "Completada",
  budget_exhausted: "Tope alcanzado",
  failed: "Fallida",
  pending: "Por revisar",
  approved: "Aprobado",
  rejected: "Rechazado",
  sent: "Enviado",
  replied: "Respondió",
  meeting: "Reunión agendada",
};
const filters: [string, string, Kind[]][] = [
  ["review", "Por revisar", ["ready", "pending", "nofit"]],
  ["ready", "Listas", ["ready"]],
  ["pending", "Falta verificar", ["pending"]],
  ["approved", "Aprobadas", ["approved"]],
  ["rejected", "Descartadas", ["rejected"]],
];
const empty: Data = {
  campaigns: [],
  companies: [],
  contacts: [],
  outreach: [],
  runs: [],
  ready: false,
};

export default function Page() {
  const [data, setData] = useState<Data>(empty),
    [tab, setTab] = useState<Tab>("Marcas"),
    [cid, select] = useState(0),
    [loaded, load] = useState(false),
    [error, err] = useState(""),
    [busy, work] = useState(false),
    [modal, open] = useState<"" | "campaign" | "brands">(""),
    [query, search] = useState(""),
    [filter, setFilter] = useState("review"),
    [openRun, showRun] = useState(0),
    [leadId, inspect] = useState(0),
    [draft, edit] = useState<Draft | null>(null);
  async function refresh() {
    const r = await fetch("/api/state", { cache: "no-store" });
    if (!r.ok) throw Error("No se pudo cargar el panel");
    setData(await r.json());
    load(true);
  }
  const close = () => {
    open("");
    inspect(0);
    edit(null);
    err("");
  };
  useEffect(() => {
    const update = () => refresh().catch((e) => err(e.message));
    update();
    const t = setInterval(update, 5000);
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
    };
    window.addEventListener("keydown", esc);
    return () => {
      clearInterval(t);
      window.removeEventListener("keydown", esc);
    };
  }, []);
  const post: Post = async (path, body) => {
    work(true);
    err("");
    try {
      const r = await fetch("/api/" + path, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Visto-Action": "review-console",
        },
        body: JSON.stringify(body),
      });
      const result = await r.json();
      if (!r.ok) throw Error(result.error);
      await refresh();
      return result;
    } catch (e) {
      err(e instanceof Error ? e.message : "Error de conexión");
      return null;
    } finally {
      work(false);
    }
  };
  const campaign =
      data.campaigns.find((c) => c.id === cid) || data.campaigns.at(-1),
    c = campaign?.config;
  const leads = data.companies.filter((x) => x.campaign_id === campaign?.id),
    people = data.contacts.filter((x) => x.campaign_id === campaign?.id),
    drafts = data.outreach.filter((x) => x.campaign_id === campaign?.id),
    runs = data.runs.filter((x) => x.campaign_id === campaign?.id);
  const running = runs.find((r) => ["queued", "running"].includes(r.status));
  const lead = leads.find((l) => l.id === leadId);
  const kinds = filters.find((f) => f[0] === filter)![2];
  const shown = c
    ? leads.filter(
        (l) =>
          kinds.includes(status(l, c).kind) &&
          (l.name + " " + l.domain).toLowerCase().includes(query.toLowerCase()),
      )
    : [];
  const channels = leads.filter(
    (l) => l.decision !== "rejected" && (l.email || l.instagram),
  );
  const go = (t: Tab) => {
    setTab(t);
    search("");
    err("");
  };
  return (
    <>
      <header className="topbar">
        <span className="logo">
          visto<i>.</i>
        </span>
        <nav aria-label="Secciones">
          {tabs.map((t) => (
            <button
              key={t}
              aria-current={tab === t ? "page" : undefined}
              onClick={() => go(t)}
            >
              {t}
            </button>
          ))}
        </nav>
      </header>
      <main>
        <div className="heading">
          <div>
            {campaign && tab !== "Campañas" && (
              <select
                aria-label="Campaña"
                value={campaign.id}
                onChange={(e) => {
                  select(+e.target.value);
                  search("");
                }}
              >
                {data.campaigns.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.config.name}
                  </option>
                ))}
              </select>
            )}
            <h1>{tab === "Marcas" ? "Marcas por descubrir" : tab}</h1>
          </div>
          <div className="actions">
            {tab === "Marcas" && campaign && (
              <>
                <button className="outline" onClick={() => open("brands")}>
                  + Agregar marca
                </button>
                <button
                  className="dark"
                  disabled={busy || !!running}
                  onClick={() =>
                    post("campaigns/" + campaign.id + "/runs", {})
                  }
                >
                  Buscar marcas
                </button>
              </>
            )}
            {tab === "Campañas" && (
              <button className="dark" onClick={() => open("campaign")}>
                + Nueva campaña
              </button>
            )}
          </div>
        </div>
        {error && !modal && !lead && !draft && (
          <div role="alert" className="alert">
            {error}
          </div>
        )}
        {running && tab !== "Actividad" && (
          <div className="progress" role="status">
            Investigando… {running.done} de {running.total || "?"} marcas
            <button className="text" onClick={() => go("Actividad")}>
              Ver detalles
            </button>
          </div>
        )}
        {!campaign || !c ? (
          <p className="empty">
            {loaded ? "Creá tu primera campaña." : "Cargando…"}
          </p>
        ) : tab === "Marcas" ? (
          <>
            <div className="filters">
              {filters.map(([key, label, k]) => (
                <button
                  key={key}
                  className="chip"
                  aria-pressed={filter === key}
                  onClick={() => setFilter(key)}
                >
                  {label}{" "}
                  {leads.filter((l) => k.includes(status(l, c).kind)).length}
                </button>
              ))}
              <input
                aria-label="Buscar marca"
                placeholder="Buscar marca"
                value={query}
                onChange={(e) => search(e.target.value)}
              />
            </div>
            <div className="catalog">
              {shown.map((l) => (
                <Card
                  key={l.id}
                  lead={l}
                  config={c}
                  post={post}
                  open={() => inspect(l.id)}
                />
              ))}
            </div>
            {!shown.length && (
              <p className="empty">
                {leads.length
                  ? "No hay marcas en esta vista."
                  : "Buscá marcas o agregá las que ya tenés en mente."}
              </p>
            )}
          </>
        ) : tab === "Campañas" ? (
          data.campaigns.map((x) => (
            <section className="row" key={x.id}>
              <div>
                <h2>{x.config.name}</h2>
                <p className="muted">
                  {x.config.market} ·{" "}
                  {data.companies.filter((l) => l.campaign_id === x.id).length}{" "}
                  marcas
                </p>
                <details>
                  <summary>Ver perfil</summary>
                  {[
                    ["Marcas de referencia", x.config.references],
                    ["Cliente ideal", x.config.icp],
                    ["Estilo", x.config.style],
                    ["Señales", x.config.signals],
                    ["Propuesta", x.config.value],
                    [
                      "Criterios",
                      x.config.criteria
                        .map((k) => `${k.name} (${k.weight})`)
                        .join(", "),
                    ],
                  ]
                    .filter(([, v]) => v)
                    .map(([k, v]) => (
                      <p key={k}>
                        <strong>{k}</strong>
                        <br />
                        {v}
                      </p>
                    ))}
                </details>
              </div>
              <div className="actions">
                <button
                  className="outline"
                  onClick={() => {
                    select(x.id);
                    go("Marcas");
                  }}
                >
                  Ver marcas
                </button>
                <button
                  className="text danger"
                  disabled={busy}
                  onClick={async () => {
                    if (
                      window.confirm(
                        `¿Eliminar la campaña "${x.config.name}" con sus marcas, mensajes y búsquedas? No se puede deshacer.`,
                      )
                    )
                      await post("campaigns/" + x.id + "/delete", {});
                  }}
                >
                  Eliminar
                </button>
              </div>
            </section>
          ))
        ) : tab === "Contactos" ? (
          <>
            {people.map((p) => (
              <section className="row" key={p.id}>
                <div>
                  <strong>{p.name}</strong>
                  <p className="muted">
                    {p.role} · {p.company} · {p.email || "Sin correo público"}
                  </p>
                </div>
                <a href={p.url} target="_blank" rel="noreferrer">
                  Fuente ↗
                </a>
              </section>
            ))}
            {channels.map((l) => (
              <section className="row" key={l.id}>
                <div>
                  <strong>{l.name}</strong>
                  <p className="muted">Canal de la marca, según su sitio</p>
                </div>
                <div className="links">
                  {l.email && <a href={"mailto:" + l.email}>{l.email}</a>}
                  {l.instagram && (
                    <a
                      href={"https://instagram.com/" + l.instagram}
                      target="_blank"
                      rel="noreferrer"
                    >
                      @{l.instagram}
                    </a>
                  )}
                </div>
              </section>
            ))}
            {!people.length && !channels.length && (
              <p className="empty">
                Acá aparecen las personas y los correos o Instagram que las
                marcas publican en su sitio.
              </p>
            )}
          </>
        ) : tab === "Mensajes" ? (
          drafts.length ? (
            drafts.map((d) => (
              <button
                className="row"
                key={d.id}
                onClick={() => edit({ ...d })}
              >
                <span>
                  <strong>{d.company}</strong>
                  <span className="muted block">
                    {states[d.status]}
                    {d.followup ? " · Seguimiento " + d.followup : ""}
                  </span>
                </span>
                <span aria-hidden>→</span>
              </button>
            ))
          ) : (
            <p className="empty">
              Aprobá una marca y su borrador aparece acá.
            </p>
          )
        ) : runs.length ? (
          runs.map((r) => (
            <div key={r.id}>
              <section className="row">
                <div>
                  <strong>
                    Búsqueda #{r.id} · {states[r.status]}
                  </strong>
                  <p className="muted">
                    {new Date(r.created_at).toLocaleString("es-MX")} · {r.done}{" "}
                    de {r.total} marcas investigadas
                    {r.budget_cents !== null &&
                      ` · USD ${(r.reserved_cents / 100).toFixed(2)} reservados de ${(r.budget_cents / 100).toFixed(2)}`}
                  </p>
                  {r.error && <p className="muted">{r.error}</p>}
                </div>
                <button
                  className="text"
                  aria-expanded={openRun === r.id}
                  onClick={() => showRun(openRun === r.id ? 0 : r.id)}
                >
                  {openRun === r.id ? "Ocultar" : "Paso a paso"}
                </button>
              </section>
              {openRun === r.id && (
                <Steps
                  run={r.id}
                  live={["queued", "running"].includes(r.status)}
                />
              )}
            </div>
          ))
        ) : (
          <p className="empty">Todavía no hubo búsquedas en esta campaña.</p>
        )}
      </main>
      {(modal || lead || draft) && (
        <div
          className={"overlay" + (lead ? " side" : "")}
          onClick={(e) => e.target === e.currentTarget && close()}
        >
          <section role="dialog" aria-modal="true" className="dialog">
            <button className="close" aria-label="Cerrar" onClick={close}>
              ×
            </button>
            {modal === "campaign" && (
              <NewCampaign
                post={post}
                busy={busy}
                done={(id) => {
                  close();
                  select(id);
                  go("Marcas");
                }}
              />
            )}
            {modal === "brands" && campaign && (
              <AddBrands
                campaign={campaign.id}
                post={post}
                busy={busy || !!running}
                done={close}
              />
            )}
            {lead && c && (
              <Sheet
                key={lead.id}
                lead={lead}
                config={c}
                people={people.filter((p) => p.company === lead.name)}
                post={post}
                busy={busy || !!running}
                messages={() => {
                  close();
                  go("Mensajes");
                }}
                removed={close}
              />
            )}
            {draft && (
              <form
                onSubmit={async (e) => {
                  e.preventDefault();
                  if (await post("outreach/" + draft.id, draft)) edit(null);
                }}
              >
                <h2>{draft.company}</h2>
                <label>
                  Mensaje
                  <textarea
                    required
                    rows={7}
                    value={draft.body}
                    onChange={(e) => edit({ ...draft, body: e.target.value })}
                  />
                </label>
                <button
                  type="button"
                  className="text"
                  onClick={() => navigator.clipboard.writeText(draft.body)}
                >
                  Copiar mensaje
                </button>
                <label>
                  Estado
                  <select
                    value={draft.status}
                    onChange={(e) => edit({ ...draft, status: e.target.value })}
                  >
                    {[
                      "pending",
                      "approved",
                      "sent",
                      "replied",
                      "meeting",
                      "rejected",
                    ].map((s) => (
                      <option key={s} value={s}>
                        {states[s]}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  Fecha de seguimiento
                  <input
                    type="date"
                    value={draft.followup || ""}
                    onChange={(e) =>
                      edit({ ...draft, followup: e.target.value })
                    }
                  />
                </label>
                <button disabled={busy} className="dark">
                  Guardar
                </button>
              </form>
            )}
            {error && <p role="alert">{error}</p>}
          </section>
        </div>
      )}
    </>
  );
}
