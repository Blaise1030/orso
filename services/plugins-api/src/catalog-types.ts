export type Category = "email" | "hosting" | "analytics" | "design";

export type EnvVar = { name: string; label: string; secret: boolean };

export type McpSpec =
  | { transport: "stdio"; package: string; env: EnvVar[] }
  | { transport: "http"; url: string; env: EnvVar[] };

export type Partner = { referral_url: string | null; disclosure: string } | null;

export type SourceEntry = {
  id: string;
  name: string;
  category: Category;
  summary: string;
  when_to_suggest: string;
  logo: string;
  partner: Partner;
  skill: { file: string; sha256: string };
  mcp?: McpSpec;
  min_app_version: string;
};

export type CatalogEntry = Omit<SourceEntry, "skill"> & {
  skill: { url: string; sha256: string };
};

export type CatalogDocument = {
  schema: 1;
  generated_at: string;
  entries: CatalogEntry[];
};
