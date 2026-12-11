import type { Outcome, Rollout } from "./types";

/** Percent of the fleet; the backend moves through the same ones. */
export const STAGES = [10, 50, 100] as const;

export const nextStage = (percent: number): number | undefined => STAGES.find((s) => s > percent);

const OUTCOMES: Record<Outcome, string> = {
  pending: "Waiting",
  updated: "Updated",
  failed: "Failed",
};

const STATES: Record<Rollout["state"], string> = {
  running: "Rolling out",
  halted: "Stopped",
  completed: "Finished",
};

export const outcomeText = (o: Outcome): string => OUTCOMES[o];
export const stateText = (s: Rollout["state"]): string => STATES[s];
