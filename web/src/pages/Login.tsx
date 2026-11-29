import { useEffect, useState, type FormEvent, type ReactNode } from "react";

import {
  acceptInvitation,
  checkAdminLink,
  checkInvitation,
  signIn,
  spendAdminLink,
} from "@app/api/admin";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { TextField } from "@app/components/TextField";
import { Wordmark } from "@app/components/Wordmark";
import { leaveFor } from "@app/leave";

export function SignIn() {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await signIn(name, password);
      leaveFor("/");
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <Shell title={<Wordmark />}>
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <TextField
          name="name"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          placeholder="Name"
          className="w-full"
          value={name}
          onChange={(e) => setName(e.target.value)}
          autoFocus
        />
        <TextField
          name="password"
          type="password"
          autoComplete="current-password"
          placeholder="Password"
          className="w-full"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button type="submit" variant="solid" disabled={busy}>
          Sign in
        </Button>
      </form>
    </Shell>
  );
}

/**
 * What an admin link opens. Using it signs you in: being shown a sign-in form afterwards is
 * asking somebody to prove what they just proved.
 */
export function AdminLink({ token }: { token: string }) {
  const [live, setLive] = useState<boolean | null>(null);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  // Whether the link is live, before somebody types a password into it.
  useEffect(() => {
    if (!token) {
      setLive(false);
      return;
    }
    checkAdminLink(token).then(
      () => setLive(true),
      () => setLive(false),
    );
  }, [token]);

  if (live === false) {
    return (
      <Shell title={<Wordmark />}>
        <p className="text-sm text-muted">
          That link has been used or has expired. Run{" "}
          <code className="text-fg">mailio admin reset</code> on the server for
          a new one.
        </p>
      </Shell>
    );
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await spendAdminLink(token, name, password);
      leaveFor("/");
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <Shell title="Set an admin's password">
      <p className="text-sm text-muted">
        The name and password you sign in to this page with. A new name becomes
        an admin; one that already exists gets this password.
      </p>
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <TextField
          name="name"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          placeholder="Name, e.g. admin"
          className="w-full"
          value={name}
          onChange={(e) => setName(e.target.value)}
          autoFocus
        />
        <TextField
          name="password"
          type="password"
          autoComplete="new-password"
          placeholder="Password, at least 8 characters"
          className="w-full"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button type="submit" variant="solid" disabled={busy || !live}>
          Save and sign in
        </Button>
      </form>
    </Shell>
  );
}

/**
 * What an invitation's link opens: the admin it is for sets their password, and is signed in, as an
 * admin link signs in.
 */
export function Invitation({ token }: { token: string }) {
  // The name the link is for, "" while it is checked, null when it is dead.
  const [name, setName] = useState<string | null>("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!token) {
      setName(null);
      return;
    }
    checkInvitation(token).then(
      (inv) => setName(inv.name),
      () => setName(null),
    );
  }, [token]);

  if (name === null) {
    return (
      <Shell title={<Wordmark />}>
        <p className="text-sm text-muted">
          That invitation has been used, revoked or has expired. Ask an admin
          for a new one.
        </p>
      </Shell>
    );
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await acceptInvitation(token, password);
      leaveFor("/");
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <Shell title="Set your password">
      <form className="flex flex-col gap-3" onSubmit={submit}>
        {/* The name these are the credentials of, which a password manager saves with the
            password. Read-only and dressed as disabled: a disabled field is left out of the form,
            and a password manager passes it over. */}
        <TextField
          name="name"
          autoComplete="username"
          aria-label="Name"
          readOnly
          className="w-full read-only:cursor-default read-only:bg-fill read-only:text-muted read-only:focus:border-line"
          value={name}
        />
        <TextField
          name="password"
          type="password"
          autoComplete="new-password"
          placeholder="Password, at least 8 characters"
          className="w-full"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoFocus
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button type="submit" variant="solid" disabled={busy || !name}>
          Save and sign in
        </Button>
      </form>
    </Shell>
  );
}

function Shell({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-6 px-4">
      <h1 className="text-2xl font-semibold">{title}</h1>
      {children}
    </main>
  );
}
