import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";

import {
  changePassword,
  deleteAdmin,
  inviteAdmin,
  listSessions,
  resetAdmin,
  revokeInvitation,
  revokeOtherSessions,
  revokeSession,
  type Admin,
  type Invitation,
} from "@app/api/admin";
import { Button } from "@app/components/Button";
import { CopyBlock } from "@app/components/CopyBlock";
import { Dialog } from "@app/components/Dialog";
import { Field } from "@app/components/Field";
import { TextField } from "@app/components/TextField";
import { leaveFor } from "@app/leave";
import {
  DeleteButton,
  Facts,
  Item,
  Section,
  useDraft,
  useSave,
  useSettling,
  when,
} from "@app/pages/admin/shared";

/** What the server refuses anything shorter than. */
const PASSWORD_MIN = 8;

/**
 * Who may sign in here: a name and a password each, and never an account. An admin is added by
 * name and sets their own password from an invitation's link; another admin's password is reset
 * the same way, and whoever lets a link lapse is locked out until there is a new one. Your own
 * password is the Password section's.
 */
export function Admins({ admins, me }: { admins: Admin[]; me: Admin }) {
  const [adding, setAdding] = useState(false);
  const [resetting, setResetting] = useState<string | null>(null);
  const admin = admins.find((a) => a.id === resetting);
  return (
    <Section
      title="Admins"
      action={<Button onClick={() => setAdding(true)}>Add admin</Button>}
    >
      <ul
        aria-label="Admins"
        className="divide-y divide-line rounded-md border border-line bg-bg text-sm"
      >
        {admins.map((a) => {
          const you = a.id === me.id;
          const invited = a.invitation_expires_at;
          return (
            <Item
              key={a.id}
              title={a.name}
              meta={
                you
                  ? "you"
                  : invited
                    ? "Invited"
                    : a.has_password
                      ? undefined
                      : "Locked out"
              }
              actions={
                <>
                  {you || invited ? null : (
                    <Button onClick={() => setResetting(a.id)}>
                      {a.has_password ? "Reset password…" : "New link…"}
                    </Button>
                  )}
                  {invited ? (
                    <DeleteButton
                      label="Revoke…"
                      what="invitation"
                      title="Revoke the invitation?"
                      confirm="Revoke"
                      facts={[
                        ["Name", a.name],
                        ["Expires", when(invited)],
                      ]}
                      note="Its link stops working, and they are locked out until there is a new one: New link…, on their row."
                      onDelete={() => revokeInvitation(a.id)}
                    />
                  ) : null}
                  <DeleteButton
                    what="admin"
                    facts={[["Name", a.name]]}
                    note={
                      you
                        ? "That is you: you are signed out."
                        : "They are signed out everywhere."
                    }
                    onDelete={() => deleteAdmin(a.id)}
                    onDeleted={you ? () => leaveFor("/login") : undefined}
                  />
                </>
              }
            />
          );
        })}
      </ul>
      <AddAdminDialog open={adding} onClose={() => setAdding(false)} />
      {admin ? (
        <ResetDialog open admin={admin} onClose={() => setResetting(null)} />
      ) : null}
    </Section>
  );
}

/** A name, then the link that admin sets their own password from. */
function AddAdminDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const { save, busy, error } = useSave();
  const [name, setName] = useDraft(open, () => "");
  const [made, setMade] = useDraft<(Admin & { invitation: Invitation }) | null>(
    open,
    () => null,
  );
  const settling = useSettling(made);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    await save(async () => setMade(await inviteAdmin(name)));
  };
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={made ? "Invitation" : "Add an admin"}
      footer={
        made ? (
          <Button variant="solid" onClick={() => !settling() && onClose()}>
            Done
          </Button>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button
              type="submit"
              form="add-admin"
              variant="solid"
              disabled={busy || !name.trim()}
            >
              Invite
            </Button>
          </>
        )
      }
    >
      {made ? (
        <ShownInvitation name={made.name} invitation={made.invitation} />
      ) : (
        <form id="add-admin" className="flex flex-col gap-3" onSubmit={submit}>
          <Field label="Name">
            <TextField
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              data-autofocus
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <p className="text-sm text-muted">
            They set their own password from a link, good for a day.
          </p>
          {error ? <p className="text-sm text-accent">{error}</p> : null}
        </form>
      )}
    </Dialog>
  );
}

/**
 * Another admin's password taken away, or a link for one locked out, asked first and then shown.
 * Taking it away is at once: a reset is for a password somebody else may know.
 */
function ResetDialog({
  open,
  admin,
  onClose,
}: {
  open: boolean;
  admin: Admin;
  onClose: () => void;
}) {
  const { save, busy, error } = useSave();
  const [made, setMade] = useDraft<Invitation | null>(open, () => null);
  const settling = useSettling(made);
  const reset = admin.has_password;
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={made ? "Invitation" : reset ? "Reset password" : "New link"}
      footer={
        made ? (
          <Button variant="solid" onClick={() => !settling() && onClose()}>
            Done
          </Button>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button
              variant={reset ? "danger" : "solid"}
              disabled={busy}
              onClick={() =>
                void save(async () => setMade(await resetAdmin(admin.id)))
              }
            >
              {reset ? "Reset" : "Make link"}
            </Button>
          </>
        )
      }
    >
      {made ? (
        <ShownInvitation name={admin.name} invitation={made} />
      ) : (
        <div className="flex flex-col gap-3">
          <Facts items={[["Name", admin.name]]} />
          <p className="text-sm text-muted">
            {reset
              ? "Their password stops working now, and they are signed out everywhere. They set a new one from a link good for a day."
              : "A link good for a day to set their password from."}
          </p>
          {error ? <p className="text-sm text-accent">{error}</p> : null}
        </div>
      )}
    </Dialog>
  );
}

/** A link just made, shown once: only its hash is kept. */
function ShownInvitation({
  name,
  invitation,
}: {
  name: string;
  invitation: Invitation;
}) {
  return (
    <div className="flex flex-col gap-3">
      <CopyBlock rows={[{ label: "Link", value: invitation.link }]} />
      <Facts
        items={[
          ["Name", name],
          ["Expires", when(invitation.expires_at)],
        ]}
      />
      <p className="text-sm text-muted">
        Whoever opens it sets this admin&apos;s password. It is shown only now.
      </p>
    </div>
  );
}

/** Your own password, changed in its dialog: a section of the page under Admins. */
export function Password() {
  const [open, setOpen] = useState(false);
  return (
    <Section
      title="Password"
      action={<Button onClick={() => setOpen(true)}>Change password…</Button>}
    >
      <p className="text-sm text-muted">
        Changing it signs out every other browser.
      </p>
      <PasswordDialog open={open} onClose={() => setOpen(false)} />
    </Section>
  );
}

/**
 * A new password for yourself, the current one first, held until Save. The current one is asked
 * for because being signed in is not knowing it: that is what keeps a borrowed session from
 * becoming a taken admin.
 */
function PasswordDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const { save, busy, error } = useSave();
  const [draft, setDraft] = useDraft(open, () => ({
    current: "",
    password: "",
    again: "",
    problem: "",
  }));
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    // Caught here because the server cannot: it gets one new password, not the two typed.
    const problem =
      draft.password.length < PASSWORD_MIN
        ? `A password needs at least ${PASSWORD_MIN} characters.`
        : draft.password !== draft.again
          ? "The two new passwords do not match."
          : "";
    setDraft({ ...draft, problem });
    if (problem) return;
    const changed = await save(() =>
      changePassword(draft.current, draft.password),
    );
    if (changed) onClose();
  };
  const password = (
    key: "current" | "password" | "again",
    label: string,
    autoComplete: string,
  ) => (
    <Field label={label}>
      <TextField
        type="password"
        autoComplete={autoComplete}
        className="w-full"
        data-autofocus={key === "current" ? true : undefined}
        value={draft[key]}
        onChange={(e) => setDraft({ ...draft, [key]: e.target.value })}
      />
    </Field>
  );
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Change password"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            form="password"
            variant="solid"
            disabled={busy || !draft.current || !draft.password || !draft.again}
          >
            Save
          </Button>
        </>
      }
    >
      <form id="password" className="flex flex-col gap-3" onSubmit={submit}>
        {password("current", "Current password", "current-password")}
        {password("password", "New password", "new-password")}
        {password("again", "New password again", "new-password")}
        <p className="text-sm text-muted">
          At least {PASSWORD_MIN} characters. Every other browser is signed out;
          this one stays.
        </p>
        {draft.problem || error ? (
          <p className="text-sm text-accent">{draft.problem || error}</p>
        ) : null}
      </form>
    </Dialog>
  );
}

/**
 * Where you are signed in, each to sign out, and all but this browser at once: a section of the
 * page under Admins, read at a glance rather than opened.
 */
export function Sessions() {
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: listSessions });
  const { save, busy, error } = useSave();
  const others = (sessions.data ?? []).filter((s) => !s.current).length;
  return (
    <Section
      title="Sessions"
      action={
        others > 0 ? (
          <Button
            disabled={busy}
            onClick={() => void save(revokeOtherSessions)}
          >
            Sign out everywhere else
          </Button>
        ) : undefined
      }
    >
      <ul
        aria-label="Sessions"
        className="divide-y divide-line rounded-md border border-line bg-bg text-sm"
      >
        {(sessions.data ?? []).map((s) => (
          <Item
            key={s.id}
            title={s.device || "A browser"}
            meta={
              s.current ? "This browser" : `Last used: ${when(s.last_seen_at)}`
            }
            actions={
              s.current ? (
                <DeleteButton
                  disabled={busy}
                  label="Sign out…"
                  what="session"
                  title="Sign this browser out?"
                  confirm="Sign out"
                  facts={[["Browser", s.device || "A browser"]]}
                  note="This is the browser you are using. Signing it out takes you to the sign-in page."
                  onDelete={() => revokeSession(s.id)}
                  onDeleted={() => leaveFor("/login")}
                />
              ) : (
                <Button
                  disabled={busy}
                  onClick={() => void save(() => revokeSession(s.id))}
                >
                  Sign out
                </Button>
              )
            }
          >
            {/* Where from, and the user agent the device was guessed from, whole, scrolling rather
                than wrapping. */}
            <span className="scroll-thin block overflow-x-auto font-mono text-xs whitespace-nowrap text-muted">
              {[s.ip, s.user_agent].filter(Boolean).join(" • ")}
            </span>
          </Item>
        ))}
      </ul>
      {error ? <p className="text-sm text-accent">{error}</p> : null}
    </Section>
  );
}
