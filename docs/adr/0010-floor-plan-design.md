# 10. Visual direction: the ventilation engineer's floor plan

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

The interface must look like it was designed for this domain, not taken from a
dashboard template, and it must not repeat SensorVigil's control-room style.
A ventilation engineer reasons about a building on its floor plan: which room,
which wall, where the air goes.

## Decision

- **Home view is the floor plan.** Rooms are drawn as a hand-written SVG
  architectural plan with thin line work. Devices appear as plan symbols on
  the walls. The plan comes from a small file that lists rooms as rectangles
  (no editor).
- **Palette:** drafting-paper background, charcoal line work. A healthy room has
  no fill. A room with a problem is filled with a hatch pattern plus colour;
  the hatch density and a text label carry the state, so colour is never the
  only signal.
- **Type:** IBM Plex Sans Condensed for annotations, IBM Plex Mono with tabular
  figures for values, both self-hosted through Fontsource.
- **Room detail and Android** reuse one "instrument card": a large current
  value, a three-hour trend line and a state symbol (✓ ▲ ■).
- **Accessibility:** each room in the plan is a focusable element with an
  accessible name that reads its state ("Bedroom, CO₂ 1,350 ppm, poor").
  Arrow keys move between rooms. A list view of the same data is one click
  away for anyone who prefers it.

## Alternatives considered

- **E-ink instrument screen.** Calm and very legible; kept for the room card.
- **Strip-chart recorder.** Strong for history, weak for "what do I do now" and
  on small screens.

## Consequences

- The plan, the hatch patterns and the trend lines are hand-written SVG
  components with no chart library.
- Hit areas and focus rings must be designed for the plan, not inherited.
