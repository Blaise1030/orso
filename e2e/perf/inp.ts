/** One Event Timing entry, as `PerformanceObserver({ type: "event" })` reports it. */
export type EventEntry = { interactionId: number; duration: number };

/** One flow's measured interactions, at one CPU speed. */
export type FlowRun = { flow: string; cpu: string; latencies: number[] };

/** The Core Web Vitals "good" limit for INP. */
export const GOOD_MS = 200;

/** One latency per interaction: the slowest of its events (a tap is pointerdown, pointerup, click). */
export function interactionLatencies(entries: EventEntry[]): number[] {
  const worst = new Map<number, number>();
  for (const e of entries) {
    if (e.interactionId > 0) worst.set(e.interactionId, Math.max(worst.get(e.interactionId) ?? 0, e.duration));
  }
  return [...worst.values()];
}

/** Nearest-rank 75th percentile. */
export function p75(values: number[]): number {
  const sorted = [...values].sort((a, b) => a - b);
  return sorted[Math.max(0, Math.ceil(sorted.length * 0.75) - 1)] ?? 0;
}

const CAUSES = "## Causes and next steps";

export function renderReport(r: { date: string; commit: string; runs: FlowRun[] }): string {
  const rows = r.runs.map((run) => {
    const p = p75(run.latencies);
    const verdict = p > GOOD_MS ? `over ${GOOD_MS} ms` : "good";
    return `| ${run.flow} | ${run.cpu} | ${run.latencies.length} | ${p} | ${Math.max(...run.latencies)} | ${verdict} |`;
  });
  const slow = [...new Set(r.runs.filter((run) => p75(run.latencies) > GOOD_MS).map((run) => run.flow))];
  return [
    `# INP benchmark, ${r.date}`,
    "",
    `Commit \`${r.commit}\`. Written by \`just inp\` (e2e/perf/inp.spec.ts): the debug daemon on the staged demo site, headless Chromium (reduced motion, 2× pixel ratio), each interaction scripted and timed on its own. Latency is the slowest Event Timing entry of the interaction; one the browser did not report was under its 16 ms floor and counts as 16. p75 is over each flow's repeated interactions; a page's real INP is close to its worst interaction, so read Max too.`,
    "",
    "| Flow | CPU | Interactions | p75 (ms) | Max (ms) | Verdict |",
    "|---|---|---|---|---|---|",
    ...rows,
    "",
    CAUSES,
    "",
    `Each flow over ${GOOD_MS} ms needs a \`### <flow>\` heading, a \`Cause:\` line and a numbered list of next steps, best first, each linking its issue.`,
    "",
    ...slow.flatMap((flow) => [`### ${flow}`, "", "Cause: ", ""]),
  ].join("\n");
}

/** Flows over the limit whose section lacks a cause or a ranked next step with an issue. */
export function missingCauses(report: string): string[] {
  const slow = new Set<string>();
  for (const line of report.split("\n")) {
    const cells = line.split("|").map((c) => c.trim());
    if (cells.at(-2) === `over ${GOOD_MS} ms`) slow.add(cells[1]);
  }
  const causes = report.split(CAUSES)[1] ?? "";
  const sections = new Map(
    causes.split(/^### /m).slice(1).map((s) => [s.slice(0, s.indexOf("\n")).trim(), s] as const),
  );
  return [...slow].filter((flow) => {
    const s = sections.get(flow) ?? "";
    const steps = s.match(/^\d+\. .*$/gm) ?? [];
    return !/^Cause: *\S/m.test(s) || steps.length === 0 || steps.some((step) => !/#\d+/.test(step));
  });
}
