"use client";
import { useEffect, useState, FormEvent } from "react";
import {
  Activity,
  ArrowRight,
  Building2,
  ChevronDown,
  ChevronRight,
  Flag,
  Globe2,
  Layers3,
  Mail,
  Play,
  Plus,
  Radio,
  Search,
  Settings2,
  Target,
  Users,
  X,
} from "lucide-react";
type Config = {
  name: string;
  market: string;
  icp: string;
  signals: string;
  value: string;
  style?: string;
  criteria: { name: string; weight: number }[];
};
type Lead = {
  id: number;
  name: string;
  domain: string;
  score: number;
  fit: boolean;
  campaign_id: number;
  evidence: {
    id: number;
    criterion: string;
    url: string;
    fact: string;
    status: string;
  }[];
};
type Person = {
  id: number;
  name: string;
  role: string;
  email: string;
  url: string;
  quote: string;
  company: string;
  campaign_id: number;
};
type Draft = {
  id: number;
  company: string;
  status: string;
  body: string;
  url: string;
  fact: string;
  followup: string | null;
  campaign_id: number;
};
type Run = {
  reserved_cents: number;
  budget_cents: number | null;
  id: number;
  status: string;
  total: number;
  done: number;
  error: string;
  created_at: string;
  campaign_id: number;
};
type Data = {
  campaigns: { id: number; config: Config }[];
  companies: Lead[];
  contacts: Person[];
  outreach: Draft[];
  runs: Run[];
  ready: boolean;
};
const navigation = [
  ["Campaigns", Flag],
  ["Companies", Building2],
  ["Contacts", Users],
  ["Outreach", Mail],
  ["Agent Runs", Activity],
] as const;
const empty: Data = {
  campaigns: [],
  companies: [],
  contacts: [],
  outreach: [],
  runs: [],
  ready: false,
};
const states: Record<string, string> = {
  queued: "En cola",
  running: "En curso",
  completed: "Completada",
  budget_exhausted: "Tope alcanzado",
  failed: "Fallida",
  pending: "Por aprobar",
  approved: "Aprobado",
  rejected: "Rechazado",
};
function Radar() {
  return (
    <div className="radar" aria-hidden>
      <div className="grid" />
      <div className="scope">
        <i />
        <i />
        <i />
        <i />
        <span className="beam" />
        <b />
        <b />
        <b />
        <b />
      </div>
    </div>
  );
}
type Step = { id: number; at: string; message: string; detail: string };
function Steps({ run, live }: { run: number; live: boolean }) {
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
function Empty({ text }: { text: string }) {
  return (
    <div className="empty">
      <Search size={21} />
      <span>{text}</span>
    </div>
  );
}
export default function Page() {
  const [data, setData] = useState<Data>(empty),
    [tab, setTab] = useState("Campaigns"),
    [cid, select] = useState(0),
    [loaded, load] = useState(false),
    [error, err] = useState(""),
    [busy, work] = useState(false),
    [modal, open] = useState(""),
    [query, filter] = useState(""),
    [openRun, showRun] = useState(0),
    [lead, inspect] = useState<Lead | null>(null),
    [draft, edit] = useState<Draft | null>(null);
  async function refresh() {
    const r = await fetch("/api/state", { cache: "no-store" });
    if (!r.ok) throw Error("No se pudo cargar el panel");
    setData(await r.json());
    load(true);
  }
  useEffect(() => {
    const update = () => refresh().catch((e) => err(e.message));
    update();
    const t = setInterval(update, 5000);
    return () => clearInterval(t);
  }, []);
  useEffect(() => {
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        open("");
        inspect(null);
        edit(null);
      }
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, []);
  const campaign =
      data.campaigns.find((c) => c.id === cid) || data.campaigns[0],
    c = campaign?.config;
  const leads = data.companies.filter((x) => x.campaign_id === campaign?.id),
    people = data.contacts.filter((x) => x.campaign_id === campaign?.id),
    drafts = data.outreach.filter((x) => x.campaign_id === campaign?.id),
    runs = data.runs.filter((x) => x.campaign_id === campaign?.id);
  const active = runs.some((r) => ["queued", "running"].includes(r.status));
  async function post(path: string, body: unknown) {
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
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget),
      v = (k: string) => String(f.get(k) || "").trim();
    const criteria = v("criteria")
      .split("\n")
      .map((line) => {
        const i = line.lastIndexOf("|");
        return {
          name: line.slice(0, i).trim(),
          weight: i > 0 ? Number(line.slice(i + 1)) : 0,
        };
      });
    const id = await post("campaigns", {
      name: v("name"),
      market: v("market"),
      icp: v("icp"),
      signals: v("signals"),
      value: v("value"),
      criteria,
      style: v("style"),
      minFollowers: Number(v("minFollowers")) || 0,
      minReviews: Number(v("minReviews")) || 0,
    });
    if (id) {
      select(id);
      open("");
      setTab("Campaigns");
    }
  }
  const state = (l: Lead, criterion: string) => {
    const found = l.evidence.filter((f) => f.criterion === criterion);
    if (found.some((f) => f.status === "yes")) return "Sí";
    return found.length ? "No" : "Sin datos";
  };
  const coverage = (l: Lead) =>
    (c?.criteria || [])
      .filter((k) => state(l, k.name) !== "Sin datos")
      .reduce((total, k) => total + k.weight, 0);
  const go = (s: string) => {
    setTab(s);
    filter("");
    err("");
  };
  const match = (s: string) => s.toLowerCase().includes(query.toLowerCase());
  const table = (
    <div className="table">
      <div className="tr th">
        <span>Empresa</span>
        <span>Dominio</span>
        <span>Encaje</span>
        <span>Ajuste ICP</span>
      </div>
      {leads
        .filter((l) => match(l.name + " " + l.domain))
        .map((l) => (
          <button className="tr" key={l.id} onClick={() => inspect(l)}>
            <strong>{l.name}</strong>
            <span>{l.domain}</span>
            <b>
              {l.score}/100
              <small style={{ display: "block", fontWeight: 400 }}>
                evidencia {coverage(l)}%
              </small>
            </b>
            <span>{l.fit ? "Confirmado" : "Sin confirmar"}</span>
          </button>
        ))}
      {!leads.some((l) => match(l.name + " " + l.domain)) && (
        <Empty
          text={
            query
              ? "Sin coincidencias"
              : "Las empresas descubiertas aparecerán aquí."
          }
        />
      )}
    </div>
  );
  return (
    <div className="shell">
      <aside>
        <div className="brand">
          <span className="logo">v</span>visto
          <span className="branddot">.</span>
        </div>
        <div className="workspace">
          <span className="square">V</span>
          <div>
            <strong>Visto</strong>
            <small>Workspace comercial</small>
          </div>
        </div>
        <label className="navlabel">WORKSPACE</label>
        <nav>
          {navigation.map(([s, I]) => (
            <button
              key={s}
              className={tab === s ? "selected" : ""}
              onClick={() => go(s)}
            >
              <I size={17} />
              {s}
            </button>
          ))}
        </nav>
        <div className="asidefoot">
          <span className="avatar">V</span>
          <div>
            <strong>Equipo Visto</strong>
            <small>Sales workspace</small>
          </div>
        </div>
      </aside>
      <main>
        <header>
          <span>Workspace</span>
          <ChevronRight size={14} />
          <strong>{tab}</strong>
          <span className="engine">
            <i /> Agent console
          </span>
        </header>
        <article>
          <div className="heading">
            <div>
              <div className="eyebrow">SALES INTELLIGENCE</div>
              <h1>{tab}</h1>
            </div>
            <button
              className="whiteBtn"
              onClick={() => {
                err("");
                open("create");
              }}
            >
              <Plus size={16} />
              Nueva campaña
            </button>
          </div>
          {error && (
            <div role="alert" className="alert">
              {error}
              <button onClick={() => err("")} aria-label="Cerrar aviso">
                <X size={14} />
              </button>
            </div>
          )}
          {campaign && c ? (
            <>
              <div className="switch">
                <Layers3 size={15} />
                <select
                  aria-label="Seleccionar campaña"
                  value={campaign.id}
                  onChange={(e) => {
                    select(+e.target.value);
                    filter("");
                  }}
                >
                  {data.campaigns.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.config.name}
                    </option>
                  ))}
                </select>
                <ChevronDown size={14} />
              </div>
              {tab === "Campaigns" && (
                <button
                  className="link"
                  disabled={busy || active}
                  onClick={async () => {
                    if (
                      window.confirm(
                        `¿Eliminar la campaña "${c.name}" con sus empresas, mensajes y ejecuciones? No se puede deshacer.`,
                      ) &&
                      (await post("campaigns/" + campaign.id + "/delete", {}))
                    )
                      select(0);
                  }}
                >
                  Eliminar campaña
                </button>
              )}
              {tab === "Campaigns" && (
                <>
                  <section className="hero">
                    <Radar />
                    <div className="herocontent">
                      <div className="herotag">
                        <Radio size={14} /> CAMPAÑA DE PROSPECCIÓN
                      </div>
                      <h2>{c.name}</h2>
                      <div className="market">
                        <Globe2 size={15} />
                        {c.market}
                        <span>·</span> B2B Outreach
                      </div>
                      <div className="actions">
                        <button
                          className="primary"
                          disabled={busy || active}
                          onClick={async () => {
                            if (
                              await post(
                                "campaigns/" + campaign.id + "/runs",
                                {},
                              )
                            )
                              go("Agent Runs");
                          }}
                        >
                          <Play size={14} fill="currentColor" />
                          {active ? "Búsqueda en curso" : "Ejecutar búsqueda"}
                        </button>
                        <button className="ghost" onClick={() => open("icp")}>
                          <Settings2 size={15} />
                          Ver ICP
                        </button>
                      </div>
                    </div>
                  </section>
                  <div className="metrics">
                    {[
                      [Building2, "Empresas", leads.length, "Companies"],
                      [Users, "Contactos", people.length, "Contacts"],
                      [
                        Mail,
                        "Por aprobar",
                        drafts.filter((x) => x.status === "pending").length,
                        "Outreach",
                      ],
                      [Activity, "Ejecuciones", runs.length, "Agent Runs"],
                    ].map(([Icon, title, num, t], i) => {
                      const I = Icon as typeof Users;
                      return (
                        <button
                          className="metric"
                          key={i}
                          onClick={() => go(String(t))}
                        >
                          <div>
                            <span className={"icon i" + i}>
                              <I size={17} />
                            </span>
                            <ArrowRight size={14} />
                          </div>
                          <strong>{String(num)}</strong>
                          <small>{String(title)}</small>
                        </button>
                      );
                    })}
                  </div>
                </>
              )}
              <section className="panel">
                <div className="panelhead">
                  <h3>
                    {tab === "Campaigns"
                      ? "Empresas descubiertas"
                      : {
                          Companies: "Empresas descubiertas",
                          Contacts: "Contactos profesionales",
                          Outreach: "Revisión de mensajes",
                          "Agent Runs": "Historial de ejecuciones",
                        }[tab]}
                  </h3>
                  {tab === "Campaigns" ? (
                    <button className="link" onClick={() => go("Companies")}>
                      Ver empresas <ArrowRight size={14} />
                    </button>
                  ) : tab === "Companies" ? (
                    <label className="search">
                      <Search size={14} />
                      <input
                        placeholder="Buscar empresa"
                        value={query}
                        onChange={(e) => filter(e.target.value)}
                      />
                    </label>
                  ) : null}
                </div>
                {tab === "Companies" && (
                  <form
                    style={{ padding: "12px 24px" }}
                    onSubmit={async (e) => {
                      e.preventDefault();
                      const form = e.currentTarget;
                      const companies = String(
                        new FormData(form).get("companies"),
                      )
                        .split("\n")
                        .filter((line) => line.trim())
                        .map((line) => {
                          const [name, url = ""] = line.split("|");
                          const site = url.trim();
                          return {
                            name: name.trim(),
                            url:
                              !site || site.includes("://")
                                ? site
                                : "https://" + site,
                          };
                        });
                      if (
                        await post("campaigns/" + campaign.id + "/companies", {
                          companies,
                        })
                      ) {
                        form.reset();
                        go("Agent Runs");
                      }
                    }}
                  >
                    <label>
                      Agregar empresas · una por línea, nombre | sitio web
                      <textarea
                        name="companies"
                        required
                        rows={3}
                        style={{ width: "100%" }}
                        placeholder="Regina Romero | reginaromero.com"
                      />
                    </label>
                    <button disabled={busy || active} className="primary">
                      Agregar e investigar
                    </button>
                  </form>
                )}
                {(tab === "Companies" || tab === "Campaigns") && table}
                {tab === "Contacts" &&
                  (people.length ? (
                    people.map((p) => (
                      <div className="row" key={p.id}>
                        <div>
                          <strong>{p.name}</strong>
                          <small>
                            {p.role} · {p.company} ·{" "}
                            {p.email || "Sin correo público"}
                          </small>
                          <small>“{p.quote}”</small>
                        </div>
                        <a href={p.url} target="_blank" rel="noreferrer">
                          Fuente ↗
                        </a>
                      </div>
                    ))
                  ) : (
                    <Empty text="Todavía no hay contactos con fuente pública." />
                  ))}
                {tab === "Outreach" &&
                  (drafts.length ? (
                    drafts.map((d) => (
                      <button
                        className="row"
                        key={d.id}
                        onClick={() => edit({ ...d })}
                      >
                        <div>
                          <strong>{d.company}</strong>
                          <small>
                            {states[d.status]}
                            {d.followup ? " · Seguimiento " + d.followup : ""}
                          </small>
                        </div>
                        <ChevronRight size={16} />
                      </button>
                    ))
                  ) : (
                    <Empty text="Los borradores para aprobación aparecerán aquí." />
                  ))}
                {tab === "Agent Runs" &&
                  (runs.length ? (
                    runs.map((r) => (
                      <div key={r.id}>
                      <div className="row">
                        <div>
                          <strong>
                            Ejecución #{r.id} · {states[r.status]}
                          </strong>
                          <small>
                            {new Date(r.created_at).toLocaleString("es-MX")} ·{" "}
                            {r.done} de {r.total} empresas investigadas
                          </small>
                          {r.budget_cents !== null && <small>Presupuesto reservado: USD {(r.reserved_cents / 100).toFixed(2)} de {(r.budget_cents / 100).toFixed(2)}</small>}
                          {r.error && <small>{r.error}</small>}
                        </div>
                        <button
                          className="link"
                          aria-expanded={openRun === r.id}
                          onClick={() => showRun(openRun === r.id ? 0 : r.id)}
                        >
                          {openRun === r.id ? "Ocultar" : "Paso a paso"}
                          <Activity size={16} />
                        </button>
                      </div>
                      {openRun === r.id && (
                        <Steps
                          run={r.id}
                          live={["queued", "running"].includes(r.status)}
                        />
                      )}
                      </div>
                    ))
                  ) : (
                    <Empty text="Todavía no se ejecutaron búsquedas en esta campaña." />
                  ))}
              </section>
            </>
          ) : (
            <Empty
              text={loaded ? "Creá tu primera campaña." : "Cargando campañas…"}
            />
          )}
        </article>
      </main>
      {(modal || lead || draft) && (
        <div className="overlay">
          <section
            role="dialog"
            aria-modal="true"
            aria-label={
              modal === "create"
                ? "Nueva campaña"
                : modal === "icp"
                  ? "Perfil de campaña"
                  : lead?.name || "Revisar mensaje"
            }
            className="dialog"
          >
            <button
              className="close"
              aria-label="Cerrar"
              onClick={() => {
                open("");
                inspect(null);
                edit(null);
              }}
            >
              <X size={19} />
            </button>
            {modal === "create" && (
              <form onSubmit={submit}>
                <h2>Nueva campaña</h2>
                {[
                  ["name", "Nombre"],
                  ["market", "Mercado objetivo"],
                  ["icp", "Perfil de cliente ideal"],
                  ["signals", "Señales comerciales"],
                  ["value", "Propuesta de valor"],
                  [
                    "criteria",
                    "Criterios y pesos · uno por línea, nombre | peso",
                  ],
                ].map(([k, label], i) => (
                  <label key={k}>
                    {label}
                    {i < 2 ? (
                      <input name={k} required />
                    ) : (
                      <textarea
                        name={k}
                        required
                        defaultValue={
                          k === "criteria" ? "Ecommerce propio | 100" : ""
                        }
                      />
                    )}
                  </label>
                ))}
                <label>
                  Estilo de marca (opcional)
                  <textarea name="style" />
                </label>
                <label>
                  Mínimo de seguidores en Instagram o TikTok
                  <input name="minFollowers" type="number" min="0" defaultValue="10000" />
                </label>
                <label>
                  Mínimo de reseñas externas
                  <input name="minReviews" type="number" min="0" defaultValue="50" />
                </label>
                <button disabled={busy} className="primary">
                  Crear campaña
                </button>
              </form>
            )}
            {modal === "icp" && c && (
              <>
                <Target size={24} />
                <h2>Perfil de campaña</h2>
                {[
                  ["Mercado", c.market],
                  ["Cliente ideal", c.icp],
                  ["Señales comerciales", c.signals],
                  ["Propuesta de valor", c.value],
                  ["Estilo de marca", c.style || "Sin requisito"],
                ].map(([k, v]) => (
                  <p key={k}>
                    <strong>{k}</strong>
                    <br />
                    {v}
                  </p>
                ))}
                <h3>Criterios de scoring</h3>
                {c.criteria.map((k) => (
                  <div className="row" key={k.name}>
                    {k.name}
                    <b>{k.weight} pts</b>
                  </div>
                ))}
              </>
            )}
            {lead && (
              <>
                <h2>{lead.name}</h2>
                <p>
                  {lead.domain} · encaje {lead.score}/100 · evidencia{" "}
                  {coverage(lead)}% ·{" "}
                  {lead.fit ? "ICP confirmado" : "ICP sin confirmar"}
                </p>
                <h3>Criterios</h3>
                {c?.criteria.map((k) => (
                  <div className="row" key={k.name}>
                    {k.name}
                    <b>{state(lead, k.name)}</b>
                  </div>
                ))}
                <h3>Evidencia recopilada</h3>
                {lead.evidence.map((f) => (
                  <p key={f.id}>
                    <strong>
                      {f.criterion}
                      {f.status === "no" && " · No"}
                    </strong>
                    <br />
                    {f.fact}
                    <br />
                    <a href={f.url} target="_blank" rel="noreferrer">
                      Consultar fuente ↗
                    </a>
                  </p>
                ))}
                <button
                  className="link"
                  disabled={busy || active}
                  onClick={async () => {
                    if (
                      window.confirm(
                        `¿Eliminar ${lead.name} de esta campaña, con su evidencia y mensajes? No se puede deshacer.`,
                      ) &&
                      (await post("leads/" + lead.id + "/delete", {}))
                    )
                      inspect(null);
                  }}
                >
                  Eliminar empresa
                </button>
              </>
            )}
            {draft && (
              <form
                onSubmit={async (e) => {
                  e.preventDefault();
                  if (await post("outreach/" + draft.id, draft)) edit(null);
                }}
              >
                <h2>Revisar mensaje</h2>
                <p>{draft.company}</p>
                <label>
                  Borrador
                  <textarea
                    required
                    rows={6}
                    value={draft.body}
                    onChange={(e) => edit({ ...draft, body: e.target.value })}
                  />
                </label>
                <p>
                  {draft.fact}
                  <br />
                  <a href={draft.url} target="_blank" rel="noreferrer">
                    Consultar fuente ↗
                  </a>
                </p>
                <label>
                  Decisión
                  <select
                    value={draft.status}
                    onChange={(e) => edit({ ...draft, status: e.target.value })}
                  >
                    {["pending", "approved", "rejected"].map((s) => (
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
                <button disabled={busy} className="primary">
                  Guardar revisión
                </button>
              </form>
            )}
            {error && <p role="alert">{error}</p>}
          </section>
        </div>
      )}
    </div>
  );
}
