import { nextStage, outcomeText, stateText } from "./rollout";

it("steps through the stages", () => {
  expect([10, 50, 100].map(nextStage)).toEqual([50, 100, undefined]);
});

it("names states and outcomes", () => {
  expect(stateText("halted")).toBe("Stopped");
  expect(outcomeText("pending")).toBe("Waiting");
});
