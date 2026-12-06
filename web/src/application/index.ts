/**
 * Application layer (web): use-cases over ports.
 *
 * A port is the seam to infrastructure. `DaemonPort` is satisfied by the
 * infrastructure daemon client (`@/infrastructure`); use-cases here take the
 * port as an argument so they can be tested with a fake, and never import
 * infrastructure or UI themselves.
 */
import type { Health, Project } from "@/domain";

/** The daemon operations application use-cases may call (port). */
export interface DaemonPort {
  listProjects: () => Promise<Project[]>;
  health: () => Promise<Health>;
}

/** Use-case: load the project list through the injected port. */
export async function listProjects(port: DaemonPort): Promise<Project[]> {
  return port.listProjects();
}

/** Use-case: is the daemon reachable and healthy? Never throws. */
export async function daemonHealthy(port: DaemonPort): Promise<boolean> {
  try {
    return (await port.health()).status === "ok";
  } catch {
    return false;
  }
}
