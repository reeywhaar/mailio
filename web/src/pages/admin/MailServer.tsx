import type { ReactNode } from "react";

import type { Account, MailStatus, Try } from "@app/api/admin";
import {
  Facts,
  Section,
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
  return (
    <Section title="Mail server">
      <Facts
        boxed
        items={[
          ["Host", <span className="font-mono">{mail.host}</span>],
          ["IMAP", "993"],
          ["SMTP", "465, 587"],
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
          ["DNS records", mail.dns_api ? "DNS API" : "By hand"],
          ...(mail.dns_api && !mail.staging
            ? ([
                [
                  "DNS API",
                  mail.published ? (
                    <Tried label="Failed" t={mail.published} />
                  ) : (
                    "Not tried yet"
                  ),
                ],
              ] as [string, ReactNode][])
            : []),
          ["Messages", all.messages.toLocaleString()],
          ["Size", sizeText(all.bytes)],
          ...(mail.staging
            ? ([
                [
                  "Staging",
                  <span className="text-warn">
                    Let's Encrypt, DNS API and DNS checks off
                  </span>,
                ],
              ] as [string, ReactNode][])
            : []),
        ]}
      />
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
