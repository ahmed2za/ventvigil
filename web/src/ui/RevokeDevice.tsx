import { useEffect, useRef, useState } from "react";
import type { Client } from "../api/client";

interface Props {
  device: string;
  client: Client;
  onRevoked: () => void;
}

/** Revoking cannot be undone, so it takes a second click. */
export function RevokeDevice({ device, client, onRevoked }: Props) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const keep = useRef<HTMLButtonElement>(null);

  // Focus lands on the safe answer, so a stray Enter changes nothing.
  useEffect(() => {
    if (asking) keep.current?.focus();
  }, [asking]);

  async function revoke() {
    setBusy(true);
    setError(null);
    try {
      await client.revoke(device);
      onRevoked();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Something went wrong.");
      setBusy(false);
    }
  }

  if (!asking) {
    return (
      <button
        ref={opener}
        type="button"
        className="linklike quiet"
        onClick={() => {
          setAsking(true);
        }}
      >
        Revoke this sensor
      </button>
    );
  }
  return (
    <div className="confirm" role="group" aria-labelledby="revoke-title">
      <p id="revoke-title">
        Revoke {device}? It can never connect again, and its room shows no sensor. Past readings are
        kept.
      </p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <button
          type="button"
          className="btn"
          ref={keep}
          disabled={busy}
          onClick={() => {
            setAsking(false);
            setError(null);
            requestAnimationFrame(() => opener.current?.focus());
          }}
        >
          Keep it
        </button>
        <button
          type="button"
          className="btn danger"
          disabled={busy}
          onClick={() => {
            void revoke();
          }}
        >
          {busy ? "Revoking..." : "Revoke for good"}
        </button>
      </div>
    </div>
  );
}
