import { checkPorts, type PortOutcome, type PortsStatus } from "@app/api/admin";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Facts, Summary, Tag, useSave, when } from "@app/pages/admin/shared";

/** Each port in the order the lists show it, with what it is for. */
const inbound: { port: number; badge: string }[] = [
  { port: 993, badge: "IMAP" },
  { port: 465, badge: "SMTP" },
  { port: 587, badge: "SMTP STARTTLS" },
  { port: 25, badge: "Incoming" },
];

/** ok when every check that ran passed, not ok when one failed, null before any ran. */
function verdict(outcomes: (PortOutcome | null)[]) {
  const ran = outcomes.filter((o): o is PortOutcome => o !== null);
  return ran.length ? ran.every((o) => o.ok) : null;
}

/**
 * The mail ports, each with what it is for and how its last check went: the Mail server card's
 * row, which opens PortsDialog.
 */
export function PortList({ ports }: { ports: PortsStatus }) {
  const byPort = new Map(ports.inbound.map((p) => [p.port, p]));
  return (
    // Wrapped, as a row's summary is, rather than a line each.
    <span className="flex flex-wrap gap-x-4">
      {inbound.map(({ port, badge }) => {
        const p = byPort.get(port);
        return (
          <Heading
            key={port}
            port={port}
            badge={badge}
            ok={p ? verdict([p.outside, p.own]) : null}
          />
        );
      })}
      <Heading
        port={25}
        badge="Outgoing"
        ok={ports.outbound ? ports.outbound.ok : null}
      />
    </span>
  );
}

function Heading({
  port,
  badge,
  ok,
}: {
  port: number;
  badge: string;
  ok: boolean | null;
}) {
  return (
    <span className="flex items-center py-0.5">
      {port}
      <Tag>{badge}</Tag>
      {ok === null ? null : ok ? <Tag>ok</Tag> : <Tag bad>!</Tag>}
    </span>
  );
}

/** A check's answer, in red when it failed. */
function result(o: PortOutcome | null) {
  return o ? (
    <span className={o.ok ? undefined : "text-accent"}>{o.text}</span>
  ) : (
    "Not checked yet"
  );
}

/**
 * Everything known about every port, a line each: when a public address last reached it since
 * mailio started, and the last check, hourly or Check now, from outside (check-host.net, or
 * Globalping when it cannot answer) and from here (mailio dialing its own name). See
 * docs/deploy.md.
 */
export function PortsDialog({
  open,
  ports,
  onClose,
}: {
  open: boolean;
  ports: PortsStatus;
  onClose: () => void;
}) {
  const { save, busy, error } = useSave();
  const byPort = new Map(ports.inbound.map((p) => [p.port, p]));
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Ports"
      footer={
        <>
          <Button disabled={busy} onClick={() => void save(checkPorts)}>
            {busy ? "Checking…" : "Check now"}
          </Button>
          <Button variant="solid" onClick={onClose}>
            Done
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <Facts
          items={[
            ["Started", when(ports.since)],
            ["Checked", ports.checked_at ? when(ports.checked_at) : "Not yet"],
          ]}
        />
        <ul
          aria-label="Ports"
          className="divide-y divide-line rounded-md border border-line"
        >
          {inbound.map(({ port, badge }) => {
            const p = byPort.get(port);
            if (!p) return null;
            return (
              <li key={port} className="flex flex-col gap-0.5 px-3 py-2">
                <Heading
                  port={port}
                  badge={badge}
                  ok={verdict([p.outside, p.own])}
                />
                <span className="text-muted">
                  <Summary
                    parts={[
                      {
                        label: "Last reached",
                        value: p.seen ? when(p.seen) : "Never",
                      },
                      { label: "From outside", value: result(p.outside) },
                      { label: "From here", value: result(p.own) },
                    ]}
                  />
                </span>
              </li>
            );
          })}
          <li className="flex flex-col gap-0.5 px-3 py-2">
            <Heading
              port={25}
              badge="Outgoing"
              ok={ports.outbound ? ports.outbound.ok : null}
            />
            <span className="text-muted">
              <Summary
                parts={[{ label: "To Gmail", value: result(ports.outbound) }]}
              />
            </span>
          </li>
        </ul>
        {error ? <p className="text-accent">{error}</p> : null}
      </div>
    </Dialog>
  );
}
