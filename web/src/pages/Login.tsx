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
  const [again, setAgain] = useState("");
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
    const problem = newPasswordProblem(password, again);
    setError(problem);
    if (problem) return;
    setBusy(true);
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
        <NewPassword
          password={password}
          again={again}
          onPassword={setPassword}
          onAgain={setAgain}
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button
          type="submit"
          variant="solid"
          disabled={busy || !live || !name.trim() || !password || !again}
        >
          Save and sign in
        </Button>
      </form>
    </Shell>
  );
}

/**
 * What an invitation's link opens, a new admin's and a reset's alike. Whether it works, and what it
 * is for, is asked before anybody types a password into it; a name is asked for only when the link
 * has none. Using it signs in, as an admin link does.
 */
export function Invitation({ token }: { token: string }) {
  // What the link is for; undefined while it is asked, null when it works no longer.
  const [link, setLink] = useState<
    Awaited<ReturnType<typeof checkInvitation>> | null | undefined
  >(undefined);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!token) {
      setLink(null);
      return;
    }
    checkInvitation(token).then(setLink, () => setLink(null));
  }, [token]);

  if (link === null) {
    return (
      <Shell title={<Wordmark />}>
        <p className="text-sm text-muted">
          That invitation has been used, revoked or has expired. Ask an admin
          for a new one.
        </p>
      </Shell>
    );
  }
  if (link === undefined) return <Shell title={<Wordmark />}>{null}</Shell>;

  const asksName = link.name === "";
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const problem = newPasswordProblem(password, again);
    setError(problem);
    if (problem) return;
    setBusy(true);
    try {
      await acceptInvitation(token, asksName ? name : "", password);
      leaveFor("/");
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <Shell
      title={link.kind === "reset" ? "Set a new password" : "Set your password"}
    >
      {asksName ? (
        <p className="text-sm text-muted">
          A name nobody here has, and a password: what you sign in with.
        </p>
      ) : null}
      <form className="flex flex-col gap-3" onSubmit={submit}>
        {asksName ? (
          <TextField
            name="name"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="Name"
            aria-label="Name"
            className="w-full"
            value={name}
            onChange={(e) => setName(e.target.value)}
            autoFocus
          />
        ) : (
          // The name these are the credentials of, which a password manager saves with the
          // password. Read-only and dressed as disabled: a disabled field is left out of the
          // form, and a password manager passes it over.
          <TextField
            name="name"
            autoComplete="username"
            aria-label="Name"
            readOnly
            className="w-full read-only:cursor-default read-only:bg-fill read-only:text-muted read-only:focus:border-line"
            value={link.name}
          />
        )}
        <NewPassword
          password={password}
          again={again}
          onPassword={setPassword}
          onAgain={setAgain}
          autoFocus={!asksName}
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button
          type="submit"
          variant="solid"
          disabled={busy || (asksName && !name.trim()) || !password || !again}
        >
          Save and sign in
        </Button>
      </form>
    </Shell>
  );
}

/** What the server refuses anything shorter than. */
const PASSWORD_MIN = 8;

/** What is wrong with a new password typed twice. Only the page can compare: the server gets one. */
function newPasswordProblem(password: string, again: string) {
  if (password.length < PASSWORD_MIN) {
    return `A password needs at least ${PASSWORD_MIN} characters.`;
  }
  if (password !== again) return "The two passwords do not match.";
  return "";
}

/** A new password, and again, so a typo is caught before it is the only way in. */
function NewPassword({
  password,
  again,
  onPassword,
  onAgain,
  autoFocus,
}: {
  password: string;
  again: string;
  onPassword: (v: string) => void;
  onAgain: (v: string) => void;
  autoFocus?: boolean;
}) {
  return (
    <>
      <TextField
        name="password"
        type="password"
        autoComplete="new-password"
        placeholder={`Password, at least ${PASSWORD_MIN} characters`}
        aria-label="Password"
        className="w-full"
        value={password}
        onChange={(e) => onPassword(e.target.value)}
        autoFocus={autoFocus}
      />
      <TextField
        name="again"
        type="password"
        autoComplete="new-password"
        placeholder="The password again"
        aria-label="The password again"
        className="w-full"
        value={again}
        onChange={(e) => onAgain(e.target.value)}
      />
    </>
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
