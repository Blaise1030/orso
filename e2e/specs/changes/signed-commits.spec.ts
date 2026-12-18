import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { test, expect } from "@playwright/test";

import { api, chatCheckpoint, startChange, startorso, type orsoEnv } from "../../fixtures/daemon";

// A user whose git config signs every commit: the checkpoint orso makes after an assistant's
// turn must carry their signature, so a branch it pushes passes "require signed commits".
let orso: orsoEnv;
let signer: string;

test.beforeAll(async () => {
  signer = fs.mkdtempSync(path.join(os.tmpdir(), "orso-signer-"));
  const program = path.join(signer, "gpg");
  fs.writeFileSync(
    program,
    "#!/bin/sh\ncat >/dev/null\necho '[GNUPG:] SIG_CREATED ' >&2\n" +
      "echo '-----BEGIN PGP SIGNATURE-----'\necho fake\necho '-----END PGP SIGNATURE-----'\n",
    { mode: 0o755 },
  );
  const config = path.join(signer, "gitconfig");
  fs.writeFileSync(config, `[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = ${program}\n[user]\n\tsigningkey = ABC123\n`);
  orso = await startorso({ env: { GIT_CONFIG_GLOBAL: config } });
});

test.afterAll(async () => {
  await orso?.stop();
  fs.rmSync(signer, { recursive: true, force: true });
});

test("a checkpoint is signed when the user's git config signs commits", async () => {
  await startChange(orso, "Signed edit");
  await chatCheckpoint(orso);
  const res = await api(orso.origin, orso.token, "GET", `/api/checkpoints?project=${encodeURIComponent(orso.projectId)}`);
  const { checkpoints } = (await res.json()) as { checkpoints: { sha: string; published: boolean }[] };
  // The list also holds the remote's published commits; this turn made the one unpublished.
  const made = checkpoints.filter((c) => !c.published);
  expect(made).toHaveLength(1);
  const commit = execFileSync("git", ["cat-file", "-p", made[0].sha], { cwd: orso.projectDir, encoding: "utf8" });
  expect(commit).toContain("\ngpgsig ");
});
