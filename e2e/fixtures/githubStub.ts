import { execFileSync } from "node:child_process";
import http from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";

export const STUB_TOKEN = "tok";
/** The user token the stub's device flow hands out with `{ app: true }`: a GitHub App's (`ghu_`). */
export const STUB_APP_TOKEN = "ghu_stub";
export const STUB_USER = {
  login: "ada",
  id: 42,
  name: "Ada Lovelace",
  avatar_url: "https://avatars.example/ada.png",
};

export type PullsPost = {
  path: string;
  body: {
    title?: string;
    head?: string;
    base?: string;
    draft?: boolean;
    body?: string;
  };
};

export type CreateRepoPost = { name?: string; private?: boolean; auto_init?: boolean };

/** Head SHA a stub PR reports when `headSha` can't resolve its branch. */
export const STUB_HEAD_SHA = "5b1e5b1e5b1e5b1e5b1e5b1e5b1e5b1e5b1e5b1e";

export type CheckRun = { status: string; conclusion: string | null };
export type Review = {
  user: { login: string };
  state: string;
  body?: string;
  commit_id?: string;
  submitted_at?: string;
};

/** A commit made through the stub's Git Data API, with the paths it added. */
export interface GitCommit {
  sha: string;
  message: string;
  parents: string[];
  files: string[];
}

/** A comment on a pull request's conversation (`/issues/{n}/comments`). */
export type IssueComment = {
  id: number;
  user: { login: string };
  body: string;
  created_at: string;
  html_url: string;
};

/** A change opened by a teammate that waits in the review inbox. */
export type ReviewPrSeed = {
  number: number;
  title: string;
  author: string;
  headSha: string;
  body?: string;
  labels?: string[];
  /** Comments already on its conversation. */
  comments?: { author: string; body: string }[];
  draft?: boolean;
  /** Head branch (default `review-<number>`). */
  head?: string;
  /** Repository the head branch lives in (default `acme/site`); another repo is a fork, null a deleted fork. */
  headRepo?: string | null;
};

/** Body of a `POST /repos/{o}/{r}/pulls/{n}/reviews` the daemon sent. */
export type ReviewPost = {
  path: string;
  body: { event?: string; body?: string; commit_id?: string };
};

/** Overrides applied to every stub PR (status endpoints read them). */
export type PrStatusPatch = {
  draft?: boolean;
  state?: "open" | "closed";
  merged?: boolean;
  checkRuns?: CheckRun[];
  reviews?: Review[];
  /** A successful deployment for the head SHA (null = none). */
  deployment?: { environment_url: string } | null;
};

export type GithubStub = {
  baseUrl: string;
  /** Bodies of every `POST /repos/{o}/{r}/pulls` the daemon sent. */
  pullsPosts: () => PullsPost[];
  /** Force pulls endpoints to return this HTTP status (null = normal). */
  setPullsStatus: (status: number | null) => void;
  /** Change PR state / checks / reviews / deployment served by the status endpoints. */
  setPrStatus: (patch: PrStatusPatch) => void;
  /** `protected` in `GET /repos/{o}/{r}/branches/main`: true by default. */
  setMainProtected: (isProtected: boolean) => void;
  /** Number of branch-protection lookups the daemon made (its `rules/branches/main` reads). */
  protectionGets: () => number;
  /** Requests to the classic `…/branches/main/protection`, which needs Administration (answered 500). */
  adminProtectionGets: () => number;
  /** `GET /repos/{o}/{r}/rules/branches/main`: a `pull_request` rule when true, else `[]`. */
  setMainRulesetRequiresPr: (requiresPr: boolean) => void;
  /** PR node ids of every GraphQL `markPullRequestReadyForReview` mutation received. */
  readyForReviewCalls: () => string[];
  /** Paths of every `PUT /repos/{o}/{r}/pulls/{n}/merge` received (answered 404: merging isn't stubbed). */
  mergeCalls: () => string[];
  /** PR node ids of every GraphQL `convertPullRequestToDraft` mutation received. */
  convertToDraftCalls: () => string[];
  /** Force `POST /graphql` to return this HTTP status (null = normal). */
  setGraphqlStatus: (status: number | null) => void;
  /** Add an open PR to the repo's list, as a teammate's change waiting for review. */
  addReviewPr: (seed: ReviewPrSeed) => void;
  /** Close a seeded PR: left out of open listings, served as `closed` everywhere else. */
  closeReviewPr: (number: number) => void;
  /** Rename a PR the daemon opened, as someone editing its title on GitHub. */
  renamePr: (number: number, title: string) => void;
  /** Bodies of every `POST …/pulls/{n}/reviews` the daemon sent. */
  reviewPosts: () => ReviewPost[];
  /** Bodies of every `POST …/issues/{n}/comments` the daemon sent. */
  commentPosts: () => { path: string; body: { body?: string } }[];
  /** Commits made through the Git Data API, oldest first, with the files each added. */
  gitCommits: () => GitCommit[];
  /** A branch's tip commit (null when the branch doesn't exist). */
  branchTip: (branch: string) => string | null;
  /** Serve `html` at `GET /sites{path}`: a deployed site a deployment's URL can point at. */
  addSitePage: (path: string, html: string) => void;
  /** The `scope` of every `POST /login/device/code` received. */
  deviceScopes: () => string[];
  /** Replace what `GET /user/repos` lists (default: `acme/site`), as access changing on GitHub;
   *  repos in `noPush` are listed without push access. */
  setRepos: (fullNames: string[], noPush?: string[]) => void;
  /** Refuse `POST /user/repos` as GitHub does until the writer approves (or installs) orso's app. */
  setCreateRepoRefused: (refused: boolean) => void;
  /** Bodies of every `POST /user/repos` that made a repository. */
  createRepoPosts: () => CreateRepoPost[];
  /** Number of `refresh_token` grants received at `/login/oauth/access_token`. */
  refreshes: () => number;
  close: () => Promise<void>;
};

type StoredPr = {
  number: number;
  title: string;
  head: string;
  /** `owner/name` the PR was opened in (its head lives there too). */
  repo: string;
  html_url: string;
  draft: boolean;
};

/** GraphQL node id GitHub would give PR `number`. */
const nodeId = (number: number) => `PR_kwStub${number}`;

export type GithubStubOptions = {
  /** Real head commit of a PR's branch (e.g. read from the bare remote); null = unknown. */
  headSha?: (ref: string) => string | null;
  /** The daemon's git URL root: `POST /user/repos` makes an empty bare `{gitRoot}/{login}/{name}.git`. */
  gitRoot?: string;
  /** Sign in as orso's GitHub App: an expiring `ghu_` token with a refresh token. */
  app?: boolean;
  /** With `app`: the signed-in token's `expires_in` (default 8 hours). */
  appExpiresIn?: number;
  /** With `app`: answer a `refresh_token` grant with `bad_refresh_token` (default: a new pair). */
  refuseRefresh?: boolean;
};

/** The pair a `refresh_token` grant returns; from then on only this token is accepted. */
export const STUB_REFRESHED = { token: "ghu_refreshed", refreshToken: "ghr_refreshed" };

/** Minimal GitHub API stub: device flow + `/user` + repos + draft pulls + GraphQL
 *  draft toggles (`markPullRequestReadyForReview`, `convertPullRequestToDraft`). */
export function startGithubStub(
  clientId = "cid",
  opts: GithubStubOptions = {},
): Promise<GithubStub> {
  let pollCount = 0;
  const deviceScopes: string[] = [];
  let refreshCount = 0;
  /** The app token the stub accepts: the signed-in one until a refresh replaces it. */
  let appToken = STUB_APP_TOKEN;
  let pullsStatus: number | null = null;
  let mainProtected = true;
  let protectionGetCount = 0;
  let adminProtectionGetCount = 0;
  let rulesetRequiresPr = false;
  let graphqlStatus: number | null = null;
  let userRepos = ["acme/site"];
  let noPushRepos = new Set<string>();
  let createRepoRefused = false;
  const createRepoPosts: CreateRepoPost[] = [];
  const readyCalls: string[] = [];
  const mergeCalls: string[] = [];
  const draftCalls: string[] = [];
  const pullsPosts: PullsPost[] = [];
  const prs: StoredPr[] = [];
  const reviewPrs: ReviewPrSeed[] = [];
  /** Seeded PRs closed with `closeReviewPr`. */
  const closedReviewPrs = new Set<number>();
  const reviewPrState = (p: ReviewPrSeed) => (closedReviewPrs.has(p.number) ? "closed" : "open");
  const reviewPosts: ReviewPost[] = [];
  const reviewsByPr = new Map<number, Review[]>();
  const reviewPrJson = (p: ReviewPrSeed) => ({
    number: p.number,
    node_id: nodeId(p.number),
    title: p.title,
    body: p.body ?? "",
    html_url: `https://github.com/acme/site/pull/${p.number}`,
    draft: p.draft ?? false,
    state: reviewPrState(p),
    merged_at: null,
    updated_at: "2026-11-01T00:00:00Z",
    user: { login: p.author },
    labels: (p.labels ?? ["orso"]).map((name) => ({ name, color: "0e8a16" })),
    head: {
      ref: p.head ?? `review-${p.number}`,
      sha: p.headSha,
      repo: p.headRepo === null ? null : { full_name: p.headRepo ?? "acme/site" },
    },
  });
  let nextPr = 1;
  const status: Required<Omit<PrStatusPatch, "draft">> & { draft: boolean | null } = {
    draft: null,
    state: "open",
    merged: false,
    checkRuns: [],
    reviews: [],
    deployment: null,
  };
  const pullJson = (p: StoredPr) => {
    const headRef = p.head.split(":").slice(1).join(":");
    return {
      number: p.number,
      node_id: nodeId(p.number),
      title: p.title,
      html_url: p.html_url,
      draft: status.draft ?? p.draft,
      state: status.state,
      merged_at: status.merged ? "2026-10-04T00:00:00Z" : null,
      head: {
        ref: headRef,
        sha: opts.headSha?.(headRef) ?? STUB_HEAD_SHA,
        repo: { full_name: p.repo },
      },
    };
  };
  const sendJson = (res: http.ServerResponse, code: number, body: unknown) => {
    res.writeHead(code, { "Content-Type": "application/json" });
    res.end(JSON.stringify(body));
  };

  const sitePages = new Map<string, string>();
  // A tiny Git Data API: blobs, trees (path → blob), commits and refs, all in memory.
  const blobs = new Map<string, Buffer>();
  const trees = new Map<string, Map<string, string>>();
  const commits = new Map<string, { tree: string; parents: string[]; message: string }>();
  const gitCommitLog: GitCommit[] = [];
  const refs = new Map<string, string>();
  let gitSeq = 0;
  const gitSha = (kind: string) => `${kind}${String(++gitSeq).padStart(40 - kind.length, "0")}`;
  const commentsByPr = new Map<number, IssueComment[]>();
  const commentPosts: { path: string; body: { body?: string } }[] = [];
  let nextCommentId = 100;
  const issueComment = (number: number, login: string, body: string): IssueComment => ({
    id: nextCommentId++,
    user: { login },
    body,
    created_at: new Date().toISOString(),
    html_url: `https://github.com/acme/site/pull/${number}#issuecomment-${nextCommentId}`,
  });
  const server = http.createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://localhost");
    // The app's token is good wherever the OAuth one is.
    const auth = req.headers.authorization === `Bearer ${appToken}` ? `Bearer ${STUB_TOKEN}` : req.headers.authorization;

    // A deployed site, framed by the review preview.
    const page = req.method === "GET" && url.pathname.startsWith("/sites/") && sitePages.get(url.pathname.slice(6));
    if (page) {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(page);
      return;
    }

    if (req.method === "POST" && url.pathname === "/login/device/code") {
      let body = "";
      req.on("data", (c) => {
        body += c;
      });
      req.on("end", () => {
        if (!body.includes(`client_id=${clientId}`)) {
          res.writeHead(400).end();
          return;
        }
        deviceScopes.push(new URLSearchParams(body).get("scope") ?? "");
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            device_code: "dev123",
            user_code: "ABCD-1234",
            verification_uri: "https://github.com/login/device",
            expires_in: 900,
            interval: 1,
          }),
        );
      });
      return;
    }

    if (req.method === "POST" && url.pathname === "/login/oauth/access_token") {
      let body = "";
      req.on("data", (c) => {
        body += c;
      });
      req.on("end", () => {
        const form = new URLSearchParams(body);
        if (form.get("grant_type") === "refresh_token") {
          refreshCount += 1;
          if (form.get("client_id") !== clientId || form.get("refresh_token") !== "ghr_stub" || opts.refuseRefresh) {
            sendJson(res, 200, { error: "bad_refresh_token", error_description: "The refresh token passed is incorrect or expired." });
            return;
          }
          appToken = STUB_REFRESHED.token;
          sendJson(res, 200, {
            access_token: STUB_REFRESHED.token,
            token_type: "bearer",
            expires_in: 28800,
            refresh_token: STUB_REFRESHED.refreshToken,
            refresh_token_expires_in: 15897600,
          });
          return;
        }
        if (!body.includes("device_code=dev123")) {
          res.writeHead(400).end();
          return;
        }
        pollCount += 1;
        res.writeHead(200, { "Content-Type": "application/json" });
        if (pollCount === 1) {
          res.end(JSON.stringify({ error: "authorization_pending" }));
        } else {
          res.end(
            JSON.stringify(
              opts.app
                ? { access_token: STUB_APP_TOKEN, token_type: "bearer", expires_in: opts.appExpiresIn ?? 28800, refresh_token: "ghr_stub", refresh_token_expires_in: 15897600 }
                : { access_token: STUB_TOKEN, token_type: "bearer" },
            ),
          );
        }
      });
      return;
    }

    if (req.method === "GET" && url.pathname === "/user") {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        res.writeHead(401, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ message: "Bad credentials" }));
        return;
      }
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify(STUB_USER));
      return;
    }

    if (req.method === "POST" && url.pathname === "/user/repos" && opts.gitRoot) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      let raw = "";
      req.on("data", (c) => {
        raw += c;
      });
      req.on("end", () => {
        if (createRepoRefused) {
          // GitHub's answer on 2026-12-25, both unapproved and not installed.
          sendJson(res, 403, { message: "Resource not accessible by integration" });
          return;
        }
        let body: CreateRepoPost = {};
        try {
          body = JSON.parse(raw || "{}") as typeof body;
        } catch {
          res.writeHead(400).end();
          return;
        }
        createRepoPosts.push(body);
        const full_name = `${STUB_USER.login}/${body.name}`;
        execFileSync("git", ["init", "-q", "--bare", "--initial-branch=main", path.join(opts.gitRoot!, `${full_name}.git`)]);
        sendJson(res, 201, { full_name, private: body.private === true, default_branch: "main", permissions: { push: true } });
      });
      return;
    }

    // One installation of orso's app, on two repositories (neither is in `/user/repos`).
    if (req.method === "GET" && url.pathname.startsWith("/user/installations")) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      const repo = (name: string, pushed_at: string) => ({
        full_name: `acme/${name}`,
        private: true,
        default_branch: "main",
        permissions: { push: true },
        pushed_at,
      });
      if (url.pathname === "/user/installations") {
        sendJson(res, 200, { total_count: 1, installations: [{ id: 7, account: { login: "acme" } }] });
      } else if (url.pathname === "/user/installations/7/repositories") {
        sendJson(res, 200, {
          total_count: 2,
          repositories: [repo("docs", "2026-12-01T00:00:00Z"), repo("blog", "2026-12-10T00:00:00Z")],
        });
      } else {
        sendJson(res, 404, { message: "Not Found" });
      }
      return;
    }

    if (req.method === "GET" && url.pathname === "/user/repos") {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        res.writeHead(401, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ message: "Bad credentials" }));
        return;
      }
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify(
          userRepos.map((full_name) => ({
            full_name,
            private: true,
            default_branch: "main",
            permissions: { push: !noPushRepos.has(full_name) },
          })),
        ),
      );
      return;
    }

    if (/^\/repos\/[^/]+\/[^/]+\/branches\/main\/protection$/.test(url.pathname)) {
      adminProtectionGetCount += 1;
      sendJson(res, 500, { message: "the classic protection endpoint needs Administration" });
      return;
    }

    // shortcut: main's tip is a commit no clone has, so Get latest always looks needed, as when
    // this route was a 404; serve the bare remote's real tip when a spec tests "Already up to date".
    if (req.method === "GET" && /^\/repos\/[^/]+\/[^/]+\/branches\/main$/.test(url.pathname)) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      sendJson(res, 200, {
        name: "main",
        commit: { sha: STUB_HEAD_SHA },
        protected: mainProtected,
      });
      return;
    }

    if (
      req.method === "GET" &&
      /^\/repos\/[^/]+\/[^/]+\/rules\/branches\/main$/.test(url.pathname)
    ) {
      protectionGetCount += 1;
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify(
          rulesetRequiresPr
            ? [{ type: "pull_request", parameters: { required_approving_review_count: 1 } }]
            : [],
        ),
      );
      return;
    }

    if (req.method === "POST" && url.pathname === "/graphql") {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      if (graphqlStatus !== null) {
        sendJson(res, graphqlStatus, { message: graphqlStatus === 403 ? "Resource not accessible" : "error" });
        return;
      }
      let raw = "";
      req.on("data", (c) => {
        raw += c;
      });
      req.on("end", () => {
        let body: { query?: string; variables?: Record<string, unknown> } = {};
        try {
          body = JSON.parse(raw) as typeof body;
        } catch {
          res.writeHead(400).end();
          return;
        }
        const markReady = body.query?.includes("markPullRequestReadyForReview");
        const toDraft = body.query?.includes("convertPullRequestToDraft");
        if (!markReady && !toDraft) {
          sendJson(res, 200, { errors: [{ message: "unsupported query" }] });
          return;
        }
        const id = Object.values(body.variables ?? {}).find((v) => typeof v === "string") as
          | string
          | undefined;
        const pr = prs.find((p) => nodeId(p.number) === id);
        if (!id || !pr) {
          const field = markReady ? "markPullRequestReadyForReview" : "convertPullRequestToDraft";
          sendJson(res, 200, {
            data: { [field]: null },
            errors: [{ type: "NOT_FOUND", message: `Could not resolve to a node with the global id of '${id}'` }],
          });
          return;
        }
        if (toDraft) {
          draftCalls.push(id);
          pr.draft = true;
          status.draft = true;
          sendJson(res, 200, {
            data: { convertPullRequestToDraft: { pullRequest: { isDraft: true } } },
          });
          return;
        }
        readyCalls.push(id);
        pr.draft = false;
        status.draft = null;
        sendJson(res, 200, {
          data: { markPullRequestReadyForReview: { pullRequest: { isDraft: false } } },
        });
      });
      return;
    }

    const pullsMatch = url.pathname.match(/^\/repos\/([^/]+)\/([^/]+)\/pulls$/);
    if (pullsMatch) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        res.writeHead(401, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ message: "Bad credentials" }));
        return;
      }
      if (pullsStatus !== null) {
        res.writeHead(pullsStatus, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ message: pullsStatus === 403 ? "Resource not accessible" : "error" }));
        return;
      }

      if (req.method === "GET") {
        const head = url.searchParams.get("head");
        const want = url.searchParams.get("state") ?? "open";
        const matching = (head ? prs.filter((p) => p.head === head) : prs).filter(
          () => want === "all" || want === status.state,
        );
        // The review inbox lists every open PR (paged); only page 1 has any.
        const page = Number(url.searchParams.get("page") ?? "1");
        // A seeded PR is found by its head too (`acme:<ref>`), as an open PR.
        const seeded = reviewPrs
          .filter((p) => !head || `acme:${p.head ?? `review-${p.number}`}` === head)
          .filter((p) => want === "all" || want === reviewPrState(p));
        const extra = page === 1 ? seeded.map(reviewPrJson) : [];
        sendJson(res, 200, page > 1 ? [] : [...matching.map(pullJson), ...extra]);
        return;
      }

      if (req.method === "POST") {
        let raw = "";
        req.on("data", (c) => {
          raw += c;
        });
        req.on("end", () => {
          let body: PullsPost["body"] = {};
          try {
            body = JSON.parse(raw) as PullsPost["body"];
          } catch {
            res.writeHead(400).end();
            return;
          }
          pullsPosts.push({ path: url.pathname, body });
          const number = nextPr++;
          const owner = pullsMatch[1]!;
          const repo = pullsMatch[2]!;
          const headRef = typeof body.head === "string" ? body.head : "";
          const stored: StoredPr = {
            number,
            title: typeof body.title === "string" ? body.title : "",
            head: `${owner}:${headRef}`,
            repo: `${owner}/${repo}`,
            html_url: `https://github.com/${owner}/${repo}/pull/${number}`,
            draft: body.draft === true,
          };
          prs.push(stored);
          res.writeHead(201, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              number: stored.number,
              node_id: nodeId(stored.number),
              title: stored.title,
              html_url: stored.html_url,
              draft: stored.draft,
              head: { ref: headRef },
            }),
          );
        });
        return;
      }
    }

    const reviewsPost = req.method === "POST" && url.pathname.match(/^\/repos\/[^/]+\/[^/]+\/pulls\/(\d+)\/reviews$/);
    if (reviewsPost) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      let raw = "";
      req.on("data", (c) => {
        raw += c;
      });
      req.on("end", () => {
        let body: ReviewPost["body"] = {};
        try {
          body = JSON.parse(raw) as ReviewPost["body"];
        } catch {
          res.writeHead(400).end();
          return;
        }
        reviewPosts.push({ path: url.pathname, body });
        const number = Number(reviewsPost[1]);
        const state = body.event === "APPROVE" ? "APPROVED" : "CHANGES_REQUESTED";
        const list = reviewsByPr.get(number) ?? [];
        list.push({
          user: { login: STUB_USER.login },
          state,
          body: body.body ?? "",
          commit_id: body.commit_id ?? "",
          submitted_at: new Date().toISOString(),
        });
        reviewsByPr.set(number, list);
        sendJson(res, 200, { id: list.length, state });
      });
      return;
    }

    const git = url.pathname.match(/^\/repos\/[^/]+\/[^/]+\/(git\/.+|contents\/.+)$/);
    if (git) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      let raw = "";
      req.on("data", (c) => {
        raw += c;
      });
      req.on("end", () => {
        const body = raw ? (JSON.parse(raw) as Record<string, unknown>) : {};
        const what = git[1]!;
        const refGet = what.match(/^git\/ref\/heads\/(.+)$/);
        if (req.method === "GET" && refGet) {
          const tip = refs.get(refGet[1]!);
          return tip ? sendJson(res, 200, { object: { sha: tip } }) : sendJson(res, 404, { message: "Not Found" });
        }
        const commitGet = what.match(/^git\/commits\/(.+)$/);
        if (req.method === "GET" && commitGet) {
          const c = commits.get(commitGet[1]!);
          return c ? sendJson(res, 200, { sha: commitGet[1], tree: { sha: c.tree } }) : sendJson(res, 404, {});
        }
        if (req.method === "POST" && what === "git/blobs") {
          const sha = gitSha("b");
          blobs.set(sha, Buffer.from(String(body.content), "base64"));
          return sendJson(res, 201, { sha });
        }
        if (req.method === "POST" && what === "git/trees") {
          const base = typeof body.base_tree === "string" ? (trees.get(body.base_tree) ?? new Map()) : new Map();
          const tree = new Map(base);
          for (const e of body.tree as { path: string; sha: string }[]) tree.set(e.path, e.sha);
          const sha = gitSha("t");
          trees.set(sha, tree);
          return sendJson(res, 201, { sha });
        }
        if (req.method === "POST" && what === "git/commits") {
          const sha = gitSha("c");
          const c = { tree: String(body.tree), parents: body.parents as string[], message: String(body.message) };
          commits.set(sha, c);
          const parentTree = c.parents[0] ? trees.get(commits.get(c.parents[0])!.tree) : undefined;
          const files = [...(trees.get(c.tree)?.keys() ?? [])].filter((p) => !parentTree?.has(p));
          gitCommitLog.push({ sha, message: c.message, parents: c.parents, files });
          return sendJson(res, 201, { sha });
        }
        const refPatch = what.match(/^git\/refs\/heads\/(.+)$/);
        if ((req.method === "POST" && what === "git/refs") || (req.method === "PATCH" && refPatch)) {
          const name = refPatch ? refPatch[1]! : String(body.ref).replace(/^refs\/heads\//, "");
          refs.set(name, String(body.sha));
          return sendJson(res, 200, { ref: `refs/heads/${name}`, object: { sha: body.sha } });
        }
        const contents = what.match(/^contents\/(.+)$/);
        if (req.method === "GET" && contents) {
          const c = commits.get(url.searchParams.get("ref") ?? "");
          const blob = c && trees.get(c.tree)?.get(decodeURIComponent(contents[1]!));
          if (!blob) return sendJson(res, 404, { message: "Not Found" });
          res.writeHead(200, { "content-type": "application/octet-stream" }).end(blobs.get(blob));
          return;
        }
        sendJson(res, 404, { message: "Not Found" });
      });
      return;
    }

    const commentsPost = req.method === "POST" && url.pathname.match(/^\/repos\/[^/]+\/[^/]+\/issues\/(\d+)\/comments$/);
    if (commentsPost) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      let raw = "";
      req.on("data", (c) => {
        raw += c;
      });
      req.on("end", () => {
        let body: { body?: string } = {};
        try {
          body = JSON.parse(raw) as { body?: string };
        } catch {
          res.writeHead(400).end();
          return;
        }
        commentPosts.push({ path: url.pathname, body });
        const number = Number(commentsPost[1]);
        const comment = issueComment(number, STUB_USER.login, body.body ?? "");
        commentsByPr.set(number, [...(commentsByPr.get(number) ?? []), comment]);
        sendJson(res, 201, comment);
      });
      return;
    }

    if (req.method === "GET" && /^\/repos\/[^/]+\/[^/]+$/.test(url.pathname)) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      sendJson(res, 200, {
        full_name: "acme/site",
        private: true,
        default_branch: "main",
        permissions: { push: true },
      });
      return;
    }

    const repoGet =
      req.method === "GET" && url.pathname.match(/^\/repos\/[^/]+\/[^/]+(\/.*)$/);
    if (repoGet) {
      if (auth !== `Bearer ${STUB_TOKEN}`) {
        sendJson(res, 401, { message: "Bad credentials" });
        return;
      }
      const rest = repoGet[1]!;
      const reviewsGet = rest.match(/^\/pulls\/(\d+)\/reviews$/);
      if (reviewsGet) {
        const mine = reviewsByPr.get(Number(reviewsGet[1]));
        sendJson(res, 200, mine ?? (reviewPrs.some((p) => p.number === Number(reviewsGet[1])) ? [] : status.reviews));
        return;
      }
      const commentsGet = rest.match(/^\/issues\/(\d+)\/comments$/);
      if (commentsGet) {
        sendJson(res, 200, commentsByPr.get(Number(commentsGet[1])) ?? []);
        return;
      }
      const commitsGet = rest.match(/^\/pulls\/(\d+)\/commits$/);
      const pushed = commitsGet && reviewPrs.find((p) => p.number === Number(commitsGet[1]));
      if (commitsGet) {
        sendJson(
          res,
          200,
          pushed
            ? [{
                sha: pushed.headSha,
                commit: { message: pushed.title, committer: { name: pushed.author, date: "2026-11-01T00:00:00Z" } },
                author: { login: pushed.author },
              }]
            : [],
        );
        return;
      }
      const pullGet = rest.match(/^\/pulls\/(\d+)$/);
      const seeded = pullGet && reviewPrs.find((p) => p.number === Number(pullGet[1]));
      if (seeded) {
        sendJson(res, 200, reviewPrJson(seeded));
        return;
      }
      // Checks and deployments are served for whatever head SHA is asked about.
      if (/^\/commits\/[0-9a-f]{40}\/check-runs$/.test(rest)) {
        sendJson(res, 200, { total_count: status.checkRuns.length, check_runs: status.checkRuns });
        return;
      }
      if (rest === "/deployments") {
        const sha = url.searchParams.get("sha");
        const list = status.deployment
          ? [{ id: 1, sha: sha ?? STUB_HEAD_SHA, environment: "preview" }]
          : [];
        sendJson(res, 200, list);
        return;
      }
      if (rest === "/deployments/1/statuses") {
        sendJson(
          res,
          200,
          status.deployment
            ? [{ state: "success", environment_url: status.deployment.environment_url }]
            : [],
        );
        return;
      }
    }

    if (req.method === "PUT" && /^\/repos\/[^/]+\/[^/]+\/pulls\/\d+\/merge$/.test(url.pathname)) {
      mergeCalls.push(url.pathname);
    }
    res.writeHead(404).end();
  });

  return new Promise((resolve, reject) => {
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address() as AddressInfo;
      resolve({
        baseUrl: `http://127.0.0.1:${port}`,
        pullsPosts: () => pullsPosts.slice(),
        setPullsStatus: (code) => {
          pullsStatus = code;
        },
        setPrStatus: (patch) => {
          Object.assign(status, patch);
        },
        setMainProtected: (isProtected) => {
          mainProtected = isProtected;
        },
        protectionGets: () => protectionGetCount,
        adminProtectionGets: () => adminProtectionGetCount,
        setMainRulesetRequiresPr: (requiresPr) => {
          rulesetRequiresPr = requiresPr;
        },
        readyForReviewCalls: () => readyCalls.slice(),
        mergeCalls: () => mergeCalls.slice(),
        convertToDraftCalls: () => draftCalls.slice(),
        addReviewPr: (seed) => {
          reviewPrs.push(seed);
          commentsByPr.set(
            seed.number,
            (seed.comments ?? []).map((c) => issueComment(seed.number, c.author, c.body)),
          );
        },
        closeReviewPr: (number) => {
          closedReviewPrs.add(number);
        },
        renamePr: (number, title) => {
          const pr = prs.find((p) => p.number === number);
          if (!pr) throw new Error(`no stub PR #${number}`);
          pr.title = title;
        },
        commentPosts: () => commentPosts.slice(),
        gitCommits: () => gitCommitLog.slice(),
        branchTip: (branch) => refs.get(branch) ?? null,
        reviewPosts: () => reviewPosts.slice(),
        setRepos: (fullNames, noPush = []) => {
          userRepos = fullNames;
          noPushRepos = new Set(noPush);
        },
        setCreateRepoRefused: (refused) => {
          createRepoRefused = refused;
        },
        createRepoPosts: () => createRepoPosts.slice(),
        addSitePage: (path, html) => {
          sitePages.set(path, html);
        },
        setGraphqlStatus: (code) => {
          graphqlStatus = code;
        },
        deviceScopes: () => deviceScopes.slice(),
        refreshes: () => refreshCount,
        close: () =>
          new Promise((done, err) => {
            server.close((e) => (e ? err(e) : done()));
          }),
      });
    });
    server.on("error", reject);
  });
}
