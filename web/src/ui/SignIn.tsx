import { useState, type SyntheticEvent } from "react";

interface Props {
  error: string | null;
  onSubmit: (email: string, password: string) => Promise<void>;
}

export function SignIn({ error, onSubmit }: Props) {
  const [busy, setBusy] = useState(false);

  async function submit(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setBusy(true);
    try {
      const email = form.get("email");
      const password = form.get("password");
      if (typeof email === "string" && typeof password === "string")
        await onSubmit(email, password);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="signin">
      <form onSubmit={(e) => void submit(e)} aria-labelledby="signin-title">
        <header>
          <h1 id="signin-title" className="brand">
            VentVigil
            <small>Indoor air quality · sign in</small>
          </h1>
        </header>
        <div className="fields">
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
          <div className="field">
            <label htmlFor="email">Email</label>
            <input id="email" name="email" type="email" autoComplete="username" required />
          </div>
          <div className="field">
            <label htmlFor="password">Password</label>
            <input
              id="password"
              name="password"
              type="password"
              autoComplete="current-password"
              required
            />
          </div>
          <button type="submit" className="btn" disabled={busy}>
            {busy ? "Signing in..." : "Sign in"}
          </button>
        </div>
      </form>
    </main>
  );
}
