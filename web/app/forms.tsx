"use client";
import { useState, FormEvent } from "react";
import type { Post } from "./types";

export function AddBrands({
  campaign,
  post,
  busy,
  done,
}: {
  campaign: number;
  post: Post;
  busy: boolean;
  done: () => void;
}) {
  const [rows, set] = useState(1);
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    const urls = f.getAll("url").map(String);
    const companies = f.getAll("name").map((name, i) => ({
      name: String(name).trim(),
      url: urls[i].includes("://") ? urls[i].trim() : "https://" + urls[i].trim(),
    }));
    if (await post("campaigns/" + campaign + "/companies", { companies }))
      done();
  }
  return (
    <form onSubmit={submit}>
      <h2>Agregar marcas</h2>
      {Array.from({ length: rows }, (_, i) => (
        <div className="pair" key={i}>
          <label>
            Nombre
            <input name="name" required />
          </label>
          <label>
            Sitio web
            <input name="url" required placeholder="marca.com" />
          </label>
        </div>
      ))}
      {rows < 5 && (
        <button type="button" className="text" onClick={() => set(rows + 1)}>
          + Otra marca
        </button>
      )}
      <button className="dark" disabled={busy}>
        Agregar e investigar
      </button>
    </form>
  );
}

export function NewCampaign({
  post,
  busy,
  done,
}: {
  post: Post;
  busy: boolean;
  done: (id: number) => void;
}) {
  const [criteria, set] = useState([
    { key: 0, name: "Ecommerce propio", weight: 60 },
    { key: 1, name: "Colaboración con creadoras", weight: 40 },
  ]);
  const total = criteria.reduce((sum, k) => sum + k.weight, 0);
  const change = (key: number, value: object) =>
    set(criteria.map((k) => (k.key === key ? { ...k, ...value } : k)));
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget),
      v = (k: string) => String(f.get(k) || "").trim();
    const id = await post("campaigns", {
      name: v("name"),
      market: v("market"),
      icp: v("icp"),
      signals: v("signals"),
      value: v("value"),
      style: v("style"),
      references: v("references"),
      minFollowers: Number(v("minFollowers")) || 0,
      minReviews: Number(v("minReviews")) || 0,
      criteria: criteria.map(({ name, weight }) => ({ name, weight })),
    });
    if (id) done(Number(id));
  }
  return (
    <form onSubmit={submit}>
      <h2>Nueva campaña</h2>
      <label>
        Nombre
        <input name="name" required />
      </label>
      <label>
        Mercado
        <input name="market" required defaultValue="México" />
      </label>
      <label>
        Marcas de referencia (opcional)
        <textarea
          name="references"
          placeholder="Carla Fernández, Pineda Covalín, Regina Romero"
        />
      </label>
      <label>
        Cliente ideal
        <textarea name="icp" required />
      </label>
      <label>
        Estilo de marca (opcional)
        <textarea name="style" />
      </label>
      <label>
        Señales comerciales
        <textarea name="signals" required />
      </label>
      <label>
        Propuesta de valor
        <textarea name="value" required />
      </label>
      <h3>Qué pesa más</h3>
      {criteria.map((k) => (
        <div className="weight" key={k.key}>
          <input
            aria-label="Criterio"
            required
            value={k.name}
            onChange={(e) => change(k.key, { name: e.target.value })}
          />
          <input
            aria-label={"Peso de " + k.name}
            type="range"
            min="5"
            max="100"
            step="5"
            value={k.weight}
            onChange={(e) => change(k.key, { weight: +e.target.value })}
          />
          <b>{k.weight}</b>
          <button
            type="button"
            className="text"
            aria-label={"Quitar " + k.name}
            onClick={() => set(criteria.filter((x) => x.key !== k.key))}
          >
            ×
          </button>
        </div>
      ))}
      <button
        type="button"
        className="text"
        onClick={() =>
          set([...criteria, { key: Date.now(), name: "", weight: 10 }])
        }
      >
        + Otro criterio
      </button>
      <p className="muted">
        Suman {total}
        {total !== 100 && " · tienen que sumar 100"}
      </p>
      <label>
        Mínimo de seguidores
        <input name="minFollowers" type="number" min="0" defaultValue="10000" />
      </label>
      <label>
        Mínimo de reseñas
        <input name="minReviews" type="number" min="0" defaultValue="50" />
      </label>
      <button className="dark" disabled={busy || total !== 100}>
        Crear campaña
      </button>
    </form>
  );
}
