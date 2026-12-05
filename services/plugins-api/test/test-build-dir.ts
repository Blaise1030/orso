import { tmpdir } from "node:os";
import { join } from "node:path";

// The test build of the fixture catalog (signed with the TEST key) goes here, never into
// generated/ or src/generated/, so a local deploy after `npm test` can't ship it. One folder per
// vitest process; vitest.config.ts points the Worker's ./generated/signed.ts import at it and
// global-setup.ts writes it, then removes it on teardown.
export const testBuildDir = join(tmpdir(), `plugins-api-test-${process.pid}`);
export const testSignedModule = join(testBuildDir, "src/generated/signed.ts");
