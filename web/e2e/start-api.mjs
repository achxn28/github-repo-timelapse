import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const temp = mkdtempSync(join(tmpdir(), "timelapse-e2e-"));
const binary = join(temp, "api");
const db = join(temp, "analyses.sqlite");
try {
  const opts = { cwd: root, stdio: "inherit" };
  execFileSync("go", ["run", "./web/e2e/seed", db], opts);
  execFileSync("go", ["build", "-o", binary, "./cmd/timelapse-api"], opts);
  // Remove Git from PATH so a failed analysis is reproducible without network access.
  const child = spawn(binary, ["-port", "3180", "-db", db], {
    cwd: temp, env: { ...process.env, PATH: temp }, stdio: "inherit",
  });
  for (const signal of ["SIGINT", "SIGTERM"]) process.once(signal, () => child.kill(signal));
  await new Promise((resolve, reject) => {
    child.once("error", reject);
    child.once("exit", (code) => { process.exitCode = code ?? 1; resolve(); });
  });
} finally {
  rmSync(temp, { recursive: true, force: true });
}
