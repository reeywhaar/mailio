import { useState, type ReactNode } from "react";

import type { Account, MailStatus, Try } from "@app/api/admin";
import { PortList, PortsDialog } from "@app/pages/admin/Ports";
import {
  Facts,
  Section,
  Tag,
  sizeText,
  stored,
  when,
} from "@app/pages/admin/shared";

/**
 * The server itself: its name, its certificate, whether DNS looks after itself, and the mail it
 * holds for every account.
 */
export function MailServer({
  mail,
  accounts,
}: {
  mail: MailStatus;
  accounts: Account[];
}) {
  const cert = mail.certificate;
  const all = stored(accounts);
  const certificate = !cert
    ? "None yet"
    : cert.issuer === "letsencrypt"
      ? `Let's Encrypt, until ${new Date(cert.not_after * 1000).toLocaleDateString(undefined, { dateStyle: "medium" })}`
      : "Self-signed";
  const renewal = mail.renewed?.error ? mail.renewed : null;
  const [ports, setPorts] = useState(false);
  return (
    <Section title="Mail server">
      <Facts
        boxed
        items={[
          ["Host", <span className="font-mono">{mail.host}</span>],
          mail.ports
            ? ["Ports", <PortList ports={mail.ports} />, () => setPorts(true)]
            : ["Ports", "993, 465, 587, 25"],
          [
            "Certificate",
            renewal ? (
              <span className="flex flex-col">
                {certificate}
                <Tried label="Renewal failed" t={renewal} />
              </span>
            ) : (
              certificate
            ),
          ],
          [
            "DNS records",
            // Published by mailio through the DNS API, with how that last went, or by hand.
            mail.dns_api && !mail.staging && mail.published ? (
              <span className="flex flex-col">
                <span>
                  DNS API
                  {mail.published.error ? <Tag bad>!</Tag> : <Tag>ok</Tag>}
                  <span className="text-faint">
                    {" "}
                    • {when(mail.published.at)}
                  </span>
                </span>
                {mail.published.error ? (
                  <span className="text-accent">{mail.published.error}</span>
                ) : null}
              </span>
            ) : mail.dns_api ? (
              "DNS API"
            ) : (
              "By hand"
            ),
          ],
          ["Messages", all.messages.toLocaleString()],
          ["Size", sizeText(all.bytes)],
          ...(mail.staging
            ? ([
                [
                  "Staging",
                  <span className="text-warn">
                    Let's Encrypt, DNS API, DNS and hourly port checks off
                  </span>,
                ],
              ] as [string, ReactNode][])
            : []),
        ]}
      />
      {mail.ports ? (
        <PortsDialog
          open={ports}
          ports={mail.ports}
          onClose={() => setPorts(false)}
        />
      ) : null}
    </Section>
  );
}

/** How a job through the DNS API last went: working, or what went wrong, and when. */
function Tried({ label, t }: { label: string; t: Try }) {
  return (
    <span className="flex flex-col">
      {t.error ? (
        <span className="text-accent">
          {label}: {t.error}
        </span>
      ) : (
        <span>Working</span>
      )}
      <span className="text-xs text-faint">{when(t.at)}</span>
    </span>
  );
}
