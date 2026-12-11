import { useCallback, useEffect, useMemo, useReducer, useState } from "react";
import { ApiError, createClient } from "../api/client";
import { connectLive } from "../api/live";
import { loadSession, saveSession } from "../api/session";
import { parsePlan, type Plan } from "../domain/plan";
import { initialState, reducer } from "../domain/state";
import { roomStatus, type RoomStatus } from "../domain/status";
import { AlertList } from "./AlertList";
import { FloorPlan } from "./FloorPlan";
import { RoomList } from "./RoomList";
import { RoomPanel } from "./RoomPanel";
import { SignIn } from "./SignIn";
import { Updates } from "./Updates";

// Devices publish every 30 s; a chart line breaks after three missed readings.
const MAX_GAP_MS = 3 * 30_000 + 5_000;

type PlanState =
  { status: "loading" } | { status: "ready"; plan: Plan } | { status: "error"; error: string };

export function App() {
  const [state, dispatch] = useReducer(reducer, null, () =>
    initialState(
      loadSession(localStorage, Date.now()),
      // Plan labels shrink below a readable size on a phone.
      window.matchMedia("(max-width: 640px)").matches ? "list" : "plan",
    ),
  );
  const [now, setNow] = useState(() => Date.now());
  const [plan, setPlan] = useState<PlanState>({ status: "loading" });
  const token = state.session?.token ?? null;
  // A new client per session keeps the token out of refs and module state.
  const client = useMemo(
    () =>
      createClient(
        () => token,
        () => {
          dispatch({ type: "signedOut" });
        },
      ),
    [token],
  );

  useEffect(() => {
    saveSession(localStorage, state.session);
  }, [state.session]);

  useEffect(() => {
    const id = setInterval(() => {
      setNow(Date.now());
    }, 15_000);
    return () => {
      clearInterval(id);
    };
  }, []);

  useEffect(() => {
    fetch("/plan.json")
      .then((r) => r.json() as Promise<unknown>)
      .then((json) => {
        setPlan({ status: "ready", plan: parsePlan(json) });
      })
      .catch((e: unknown) => {
        setPlan({ status: "error", error: e instanceof Error ? e.message : "unreadable plan" });
      });
  }, []);

  const load = useCallback(async () => {
    dispatch({ type: "loading" });
    try {
      dispatch({ type: "loaded", overview: await client.overview() });
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) {
        dispatch({
          type: "loadFailed",
          error: e instanceof Error ? e.message : "Something went wrong.",
        });
      }
    }
  }, [client]);

  useEffect(() => {
    if (!token) return;
    void load();
    const scheme = location.protocol === "https:" ? "wss" : "ws";
    return connectLive(
      {
        onEvent: (event) => {
          dispatch({ type: "event", event });
        },
        onStatus: (status) => {
          dispatch({ type: "live", status });
        },
        onConnected: () => void load(), // catch up on anything missed while disconnected
        // Browsers hide the handshake status; a 401 here signs an ended session out.
        onLost: () => void client.overview().catch(() => undefined),
      },
      { url: `${scheme}://${location.host}/api/v1/events`, token },
    );
  }, [token, load, client]);

  const statuses = useMemo(() => {
    const devices = Object.values(state.devices);
    return new Map<string, RoomStatus>(
      state.rooms.map((r) => [r.id, roomStatus(r.id, devices, state.alerts)]),
    );
  }, [state.rooms, state.devices, state.alerts]);

  if (!state.session) {
    return (
      <SignIn
        error={state.signInError}
        onSubmit={async (email, password) => {
          try {
            dispatch({ type: "signedIn", session: await client.signIn(email, password) });
          } catch (e) {
            dispatch({
              type: "signInFailed",
              error: e instanceof Error ? e.message : "Sign-in failed.",
            });
          }
        }}
      />
    );
  }

  const select = (room: string) => {
    dispatch({ type: "select", room });
  };
  const selectedRoom = state.rooms.find((r) => r.id === state.selected);
  const selectedStatus = selectedRoom && statuses.get(selectedRoom.id);
  const unplaced =
    plan.status === "ready"
      ? state.rooms.filter((r) => !plan.plan.rooms.some((p) => p.room === r.id))
      : [];
  const view = state.view === "plan" && plan.status === "error" ? "list" : state.view;

  return (
    <div className="app">
      <header className="titleblock">
        <h1 className="brand">
          VentVigil
          <small>Indoor air quality</small>
        </h1>
        <dl className="sheet">
          <div>
            <dt>Drawing</dt>
            <dd>{plan.status === "ready" ? plan.plan.title : "Rooms"}</dd>
          </div>
          <div>
            <dt>Rooms</dt>
            <dd className="num">{state.rooms.length}</dd>
          </div>
          <div>
            <dt>Open alerts</dt>
            <dd className="num">{state.alerts.length}</dd>
          </div>
          <div>
            <dt>Live</dt>
            <dd className="live" aria-live="polite">
              <LiveMark status={state.live} />
              {state.live === "open"
                ? "Connected"
                : state.live === "connecting"
                  ? "Connecting..."
                  : "Reconnecting..."}
            </dd>
          </div>
        </dl>
        <div className="controls">
          <div role="group" aria-label="View" className="controls">
            <button
              type="button"
              className="btn"
              aria-pressed={view === "plan"}
              disabled={plan.status === "error"}
              onClick={() => {
                dispatch({ type: "view", view: "plan" });
              }}
            >
              Plan
            </button>
            <button
              type="button"
              className="btn"
              aria-pressed={view === "list"}
              onClick={() => {
                dispatch({ type: "view", view: "list" });
              }}
            >
              List
            </button>
            <button
              type="button"
              className="btn"
              aria-pressed={view === "updates"}
              onClick={() => {
                dispatch({ type: "view", view: "updates" });
              }}
            >
              Updates
            </button>
          </div>
          <button
            type="button"
            className="btn"
            onClick={() => {
              void client.signOut().catch(() => undefined);
              dispatch({ type: "signedOut" });
            }}
          >
            Sign out
          </button>
        </div>
      </header>

      <main className="workspace">
        <div>
          {view === "updates" ? (
            <Updates client={client} devices={state.devices} rooms={state.rooms} now={now} />
          ) : state.data.status === "error" && state.rooms.length === 0 ? (
            <div className="notice" role="alert">
              <p>Could not load your rooms: {state.data.error}</p>
              <button type="button" className="btn" onClick={() => void load()}>
                Try again
              </button>
            </div>
          ) : state.data.status !== "ready" && state.rooms.length === 0 ? (
            <p className="notice" aria-busy="true">
              Loading rooms...
            </p>
          ) : state.rooms.length === 0 ? (
            <div className="notice">
              <p>No rooms yet.</p>
              <p className="muted">
                Add a device from the Android app, or start the simulator with docker compose.
              </p>
            </div>
          ) : view === "list" ? (
            <>
              {plan.status === "error" && (
                <p className="error" role="alert">
                  The floor plan could not be read ({plan.error}), so rooms are shown as a list.
                </p>
              )}
              <RoomList rooms={state.rooms} statuses={statuses} now={now} onSelect={select} />
            </>
          ) : plan.status === "ready" ? (
            <figure className="plan">
              <FloorPlan
                plan={plan.plan}
                rooms={state.rooms}
                statuses={statuses}
                selected={state.selected}
                onSelect={select}
              />
              <figcaption>
                <span>
                  Hatching marks rooms outside their limits: sparse fair, dense poor, crossed bad.
                  Dashed: no signal.
                </span>
              </figcaption>
              {unplaced.length > 0 && (
                <div className="unplaced">
                  <span className="muted">Not on the plan:</span>
                  {unplaced.map((r) => (
                    <button
                      key={r.id}
                      type="button"
                      className="linklike"
                      onClick={() => {
                        select(r.id);
                      }}
                    >
                      {r.name}
                    </button>
                  ))}
                </div>
              )}
            </figure>
          ) : (
            <p className="notice" aria-busy="true">
              Loading the plan...
            </p>
          )}
        </div>

        <aside className="panel" aria-label="Details">
          <section aria-labelledby="alerts-title">
            <h2 id="alerts-title">Open alerts</h2>
            <AlertList
              alerts={state.alerts}
              devices={state.devices}
              rooms={state.rooms}
              now={now}
              onSelect={select}
            />
          </section>
          {selectedRoom && selectedStatus ? (
            <RoomPanel
              key={selectedRoom.id}
              room={selectedRoom}
              status={selectedStatus}
              client={client}
              onRevoked={() => void load()}
              now={now}
              maxGapMs={MAX_GAP_MS}
            />
          ) : (
            state.rooms.length > 0 && (
              <section>
                <p className="meta">
                  Select a room on the plan to see its readings and the last 24 hours.
                </p>
              </section>
            )
          )}
        </aside>
      </main>
    </div>
  );
}

function LiveMark({ status }: { status: string }) {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
      {status === "open" ? (
        <circle cx="6" cy="6" r="5" fill="var(--live)" />
      ) : (
        <circle
          cx="6"
          cy="6"
          r="4.5"
          fill="none"
          stroke="var(--ink-2)"
          strokeWidth="1.5"
          strokeDasharray="2 2"
        />
      )}
    </svg>
  );
}
