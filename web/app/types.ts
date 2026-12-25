export type Criterion = { name: string; weight: number };
export type Config = {
  name: string;
  market: string;
  icp: string;
  signals: string;
  value: string;
  style?: string;
  references?: string;
  criteria: Criterion[];
};
export type Evidence = {
  id: number;
  criterion: string;
  url: string;
  fact: string;
  status: string;
};
export type Lead = {
  id: number;
  name: string;
  domain: string;
  score: number;
  fit: boolean;
  campaign_id: number;
  decision: "" | "approved" | "rejected";
  reason: string;
  photos: string[];
  instagram: string;
  email: string;
  researching: boolean;
  evidence: Evidence[];
};
export type Person = {
  id: number;
  name: string;
  role: string;
  email: string;
  url: string;
  quote: string;
  company: string;
  campaign_id: number;
};
export type Draft = {
  id: number;
  lead_id: number;
  company: string;
  status: string;
  body: string;
  url: string;
  fact: string;
  followup: string | null;
  campaign_id: number;
};
export type Run = {
  id: number;
  status: string;
  total: number;
  done: number;
  error: string;
  created_at: string;
  campaign_id: number;
  reserved_cents: number;
  budget_cents: number | null;
};
export type Data = {
  campaigns: { id: number; config: Config }[];
  companies: Lead[];
  contacts: Person[];
  outreach: Draft[];
  runs: Run[];
  ready: boolean;
};
export type Post = (path: string, body: unknown) => Promise<unknown>;
