import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";

import {
  createRelay,
  deleteRelay,
  listAccounts,
  setSettings,
  testRelay,
  updateRelay,
  type Relay,
  type Security,
  type Settings,
} from "@app/api/admin";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Field, Select } from "@app/components/Field";
import { TextField } from "@app/components/TextField";
import {
  DeleteButton,
  Facts,
  Item,
  Section,
  relayName,
  useDraft,
  useSave,
} from "@app/pages/admin/shared";

/** How mail goes out: the default relay and the list, which the dialog changes. */
export function Sending({
  settings,
  relays,
}: {
  settings: Settings;
  relays: Relay[];
}) {
  const [open, setOpen] = useState(false);
  return (
    <Section
      title="Sending"
      action={<Button onClick={() => setOpen(true)}>Configure sending…</Button>}
    >
      <Facts
        boxed
        items={[
          ["Default", relayName(settings.relay_id, relays)],
          ["Relays", relays.map((r) => r.label).join(", ") || "None"],
        ]}
      />
      <SendingDialog
        open={open}
        onClose={() => setOpen(false)}
        settings={settings}
        relays={relays}
      />
    </Section>
  );
}

/**
 * The relays, each added or changed in a dialog of its own, and the default among them, held
 * until Save.
 */
function SendingDialog({
  open,
  onClose,
  settings,
  relays,
}: {
  open: boolean;
  onClose: () => void;
  settings: Settings;
  relays: Relay[];
}) {
  const { save, busy, error } = useSave();
  const [relay, setRelay] = useDraft(open, () => settings.relay_id ?? "");
  // The relay being edited; null adds one. undefined is no dialog.
  const [editing, setEditing] = useState<Relay | null | undefined>(undefined);
  const [testing, setTesting] = useState<Relay | null>(null);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const ok = await save(() =>
      setSettings({ ...settings, relay_id: relay || null }),
    );
    if (ok) onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Sending"
      wide
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form="sending" variant="solid" disabled={busy}>
            Save
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <div className="flex items-center gap-2">
          <span className="caps text-muted">Relays</span>
          <span className="flex-1" />
          <Button disabled={busy} onClick={() => setEditing(null)}>
            Add relay
          </Button>
        </div>
        {relays.length ? (
          <ul className="divide-y divide-line rounded-md border border-line bg-bg">
            {relays.map((r) => (
              <Item
                key={r.id}
                title={r.label}
                detail={`${r.host}:${r.port}`}
                actions={
                  <>
                    <Button disabled={busy} onClick={() => setTesting(r)}>
                      Test…
                    </Button>
                    <Button disabled={busy} onClick={() => setEditing(r)}>
                      Edit…
                    </Button>
                    <DeleteButton
                      disabled={busy}
                      what="relay"
                      facts={[
                        ["Label", r.label],
                        ["Host", `${r.host}:${r.port}`],
                      ]}
                      note="A relay that is the default or a domain's is kept until it is not."
                      onDelete={() => deleteRelay(r.id)}
                    />
                  </>
                }
              />
            ))}
          </ul>
        ) : (
          <p className="text-faint">No relays yet.</p>
        )}
        <form
          id="sending"
          onSubmit={submit}
          className="border-t border-line pt-3"
        >
          <Field
            label="Default"
            hint="Built-in: straight to each recipient's server, on port 25."
          >
            <Select value={relay} onChange={(e) => setRelay(e.target.value)}>
              <option value="">Built-in</option>
              {relays.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.label}
                </option>
              ))}
            </Select>
          </Field>
        </form>
        {error ? <p className="text-accent">{error}</p> : null}
      </div>
      <RelayDialog
        open={editing !== undefined}
        relay={editing ?? null}
        onClose={() => setEditing(undefined)}
      />
      {testing ? (
        <TestRelayDialog
          open
          relay={testing}
          onClose={() => setTesting(null)}
        />
      ) : null}
    </Dialog>
  );
}

/** The From choice that is typed rather than an account's. */
const TYPED = "";

/**
 * A test message through a relay, now: from an account's address or one typed, which the relay
 * has to send for, to anybody. Sending is the test, so the result is the relay's own answer.
 */
function TestRelayDialog({
  open,
  relay,
  onClose,
}: {
  open: boolean;
  relay: Relay;
  onClose: () => void;
}) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: listAccounts });
  // In the API's order: by domain, then name.
  const addresses = (accounts.data ?? []).map((a) => a.address);
  const { save, busy, error } = useSave();
  const [draft, setDraft] = useDraft(open, () => ({
    from: addresses[0] ?? TYPED,
    typed: "",
    to: "",
  }));
  const [sent, setSent] = useDraft<{ from: string; to: string } | null>(
    open,
    () => null,
  );
  const from = draft.from === TYPED ? draft.typed.trim() : draft.from;
  const to = draft.to.trim();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    await save(async () => {
      await testRelay(relay.id, from, to);
      setSent({ from, to });
    });
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={sent ? "Sent" : "Send a test"}
      footer={
        sent ? (
          <Button variant="solid" onClick={onClose}>
            Done
          </Button>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button
              type="submit"
              form="test-relay"
              variant="solid"
              disabled={busy || !from || !to}
            >
              Send
            </Button>
          </>
        )
      }
    >
      {sent ? (
        <div className="flex flex-col gap-3 text-sm">
          <Facts
            items={[
              ["Relay", relay.label],
              ["From", sent.from],
              ["To", sent.to],
            ]}
          />
          <p className="text-muted">
            The relay accepted it. Whether it arrives is up to the servers after
            it.
          </p>
        </div>
      ) : (
        <form id="test-relay" className="flex flex-col gap-3" onSubmit={submit}>
          <Facts
            items={[
              ["Relay", relay.label],
              ["Host", `${relay.host}:${relay.port}`],
            ]}
          />
          <Field
            label="From"
            hint="An address the relay sends for: often only the one it signs in as."
          >
            <Select
              value={draft.from}
              onChange={(e) => setDraft({ ...draft, from: e.target.value })}
            >
              {addresses.map((a) => (
                <option key={a} value={a}>
                  {a}
                </option>
              ))}
              <option value={TYPED}>Another address</option>
            </Select>
          </Field>
          {draft.from === TYPED ? (
            <TextField
              aria-label="From address"
              placeholder="name@example.net"
              inputMode="email"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              value={draft.typed}
              onChange={(e) => setDraft({ ...draft, typed: e.target.value })}
            />
          ) : null}
          <Field label="To">
            <TextField
              placeholder="someone@example.net"
              inputMode="email"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              data-autofocus
              value={draft.to}
              onChange={(e) => setDraft({ ...draft, to: e.target.value })}
            />
          </Field>
          {error ? <p className="text-sm text-accent">{error}</p> : null}
        </form>
      )}
    </Dialog>
  );
}

/**
 * Adding a relay, or changing one. The password is never shown: left empty, the stored one is
 * kept.
 */
function RelayDialog({
  open,
  relay,
  onClose,
}: {
  open: boolean;
  relay: Relay | null;
  onClose: () => void;
}) {
  const { save, busy, error } = useSave();
  const [draft, setDraft] = useDraft(open, () => ({
    label: relay?.label ?? "",
    host: relay?.host ?? "",
    port: String(relay?.port ?? 587),
    security: relay?.security ?? ("starttls" as Security),
    username: relay?.username ?? "",
    password: "",
  }));
  const set = (change: Partial<typeof draft>) =>
    setDraft({ ...draft, ...change });

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const input = { ...draft, port: Number(draft.port) };
    const ok = await save(() =>
      relay ? updateRelay(relay.id, input) : createRelay(input),
    );
    if (ok) onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={relay ? `Change ${relay.label}` : "Add a relay"}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            form="relay"
            variant="solid"
            disabled={busy || !draft.label.trim() || !draft.host.trim()}
          >
            Save
          </Button>
        </>
      }
    >
      <form id="relay" className="flex flex-col gap-3" onSubmit={submit}>
        <Field label="Label">
          <TextField
            placeholder="e.g. Gmail"
            autoComplete="off"
            data-autofocus
            value={draft.label}
            onChange={(e) => set({ label: e.target.value })}
          />
        </Field>
        <div className="flex flex-wrap gap-2">
          <Field label="Host" className="min-w-40 flex-1">
            <TextField
              placeholder="smtp.relay.example"
              autoComplete="off"
              value={draft.host}
              onChange={(e) => set({ host: e.target.value })}
            />
          </Field>
          <Field label="Port" className="w-20">
            <TextField
              inputMode="numeric"
              value={draft.port}
              onChange={(e) => set({ port: e.target.value })}
            />
          </Field>
          <Field label="Encryption">
            <Select
              value={draft.security}
              onChange={(e) => set({ security: e.target.value as Security })}
            >
              <option value="starttls">STARTTLS</option>
              <option value="implicit">TLS</option>
            </Select>
          </Field>
        </div>
        <Field label="Username">
          <TextField
            autoComplete="off"
            value={draft.username}
            onChange={(e) => set({ username: e.target.value })}
          />
        </Field>
        <Field label="Password">
          <TextField
            type="password"
            autoComplete="new-password"
            placeholder={relay?.has_password ? "Unchanged" : ""}
            value={draft.password}
            onChange={(e) => set({ password: e.target.value })}
          />
        </Field>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </form>
    </Dialog>
  );
}
