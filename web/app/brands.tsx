"use client";
import { useState } from "react";
import { answer, coverage, status } from "./brand";
import type { Config, Lead, Person, Post } from "./types";

const tone = { Sí: "yes", No: "no", "Sin datos": "unknown" };
const reasons = ["Se ve barata", "Otra categoría", "Muy chica", "Otro motivo"];

export function Decision({ lead, post }: { lead: Lead; post: Post }) {
  const [asking, ask] = useState(false);
  const decide = (decision: string, reason = "") =>
    post("leads/" + lead.id + "/decision", { decision, reason });
  if (lead.decision)
    return (
      <div className="decision">
        <span className="muted">
          {lead.decision === "approved"
            ? "Aprobada"
            : "Descartada" + (lead.reason ? ": " + lead.reason : "")}
        </span>
        <button className="text" onClick={() => decide("")}>
          Deshacer
        </button>
      </div>
    );
  if (asking)
    return (
      <div className="decision">
        <span className="muted">¿Por qué?</span>
        {reasons.map((r) => (
          <button key={r} className="chip" onClick={() => decide("rejected", r)}>
            {r}
          </button>
        ))}
        <button className="text" onClick={() => ask(false)}>
          Cancelar
        </button>
      </div>
    );
  return (
    <div className="decision">
      <button className="dark grow" onClick={() => decide("approved")}>
        Aprobar
      </button>
      <button className="outline" onClick={() => ask(true)}>
        Descartar
      </button>
    </div>
  );
}

function Photo({ src, name }: { src?: string; name: string }) {
  const [broken, fail] = useState("");
  if (!src || broken === src)
    return (
      <div className="photo blank" aria-hidden>
        {name.slice(0, 1)}
      </div>
    );
  return (
    <img
      className="photo"
      src={src}
      alt={"Imagen del sitio de " + name}
      loading="lazy"
      referrerPolicy="no-referrer"
      onError={() => fail(src)}
    />
  );
}

export function Card({
  lead,
  config,
  post,
  open,
}: {
  lead: Lead;
  config: Config;
  post: Post;
  open: () => void;
}) {
  const s = status(lead, config);
  return (
    <article className="card">
      <button className="cardopen" onClick={open}>
        <Photo src={lead.photos[0]} name={lead.name} />
        <span className="cardname">{lead.name}</span>
        <span className="muted">
          {lead.instagram ? "@" + lead.instagram : lead.domain}
        </span>
        <span className={"tag " + s.kind}>{s.label}</span>
      </button>
      <Decision lead={lead} post={post} />
    </article>
  );
}

export function Sheet({
  lead,
  config,
  people,
  post,
  busy,
  messages,
  removed,
}: {
  lead: Lead;
  config: Config;
  people: Person[];
  post: Post;
  busy: boolean;
  messages: () => void;
  removed: () => void;
}) {
  const [editing, edit] = useState(false);
  const s = status(lead, config);
  const social = lead.evidence.filter((f) => f.criterion === "Validación social");
  const notes = lead.evidence.filter(
    (f) => f.criterion === "ICP" || f.criterion === "Estilo de marca",
  );
  return (
    <>
      <h2 className="title">{lead.name}</h2>
      <p className="links">
        <a href={"https://" + lead.domain} target="_blank" rel="noreferrer">
          {lead.domain}
        </a>
        {lead.instagram && (
          <a
            href={"https://instagram.com/" + lead.instagram}
            target="_blank"
            rel="noreferrer"
          >
            @{lead.instagram}
          </a>
        )}
        {lead.email && <a href={"mailto:" + lead.email}>{lead.email}</a>}
        <span className={"tag " + s.kind}>{s.label}</span>
      </p>
      <div className="photos">
        {[0, 1, 2].map((i) => (
          <Photo key={i} src={lead.photos[i]} name={lead.name} />
        ))}
      </div>
      <Decision lead={lead} post={post} />
      {lead.decision === "approved" && (
        <button className="text" onClick={messages}>
          Ver el borrador del mensaje
        </button>
      )}
      <div className="toolbar">
        <button
          className="outline"
          disabled={busy || lead.researching}
          onClick={() => post("leads/" + lead.id + "/research", {})}
        >
          {lead.researching ? "Investigando…" : "Volver a investigar"}
        </button>
        <button className="outline" onClick={() => edit(!editing)}>
          Corregir datos
        </button>
        <button
          className="text danger"
          disabled={busy}
          onClick={async () => {
            if (
              window.confirm(
                `¿Eliminar ${lead.name} de esta campaña, con su evidencia y mensajes? No se puede deshacer.`,
              ) &&
              (await post("leads/" + lead.id + "/delete", {}))
            )
              removed();
          }}
        >
          Eliminar
        </button>
      </div>
      {editing && (
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            if (
              await post("leads/" + lead.id + "/research", {
                name: f.get("name"),
                url: f.get("url"),
              })
            )
              edit(false);
          }}
        >
          <label>
            Nombre
            <input name="name" required defaultValue={lead.name} />
          </label>
          <label>
            Sitio web
            <input name="url" required defaultValue={lead.domain} />
          </label>
          <button className="dark" disabled={busy}>
            Guardar y volver a investigar
          </button>
        </form>
      )}
      <h3>Lo que sabemos</h3>
      {config.criteria.map((k) => (
        <div className="line" key={k.name}>
          <span>{k.name}</span>
          <b className={"answer " + tone[answer(lead, k.name)]}>
            {answer(lead, k.name)}
          </b>
        </div>
      ))}
      {[...social, ...notes].map((f) => (
        <p key={f.id}>
          <strong>{f.criterion}</strong>
          <br />
          {f.fact}
        </p>
      ))}
      {people.map((p) => (
        <p key={p.id}>
          <strong>{p.name}</strong> · {p.role}
          <br />
          {p.email || "Sin correo público"}
        </p>
      ))}
      <details>
        <summary>
          Ver fuentes · encaje {lead.score}/100, evidencia{" "}
          {coverage(lead, config)}%
        </summary>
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
      </details>
    </>
  );
}
