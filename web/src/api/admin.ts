import { request } from "@app/api/transport";

/**
 * The catch-all: what happens to mail for an address nobody has. Forward delivers it to one
 * account's INBOX, junk to its Junk folder.
 */
export type Unknown = "reject" | "drop" | "forward" | "junk";

/** What the default can be: forward and junk go to one account, which only a domain chooses. */
export type DefaultUnknown = Exclude<Unknown, "forward" | "junk">;

/** Whether a catch-all goes to an account. */
export const toAccount = (u: Unknown | "") => u === "forward" || u === "junk";

/** What receivers do with mail forging a domain, which mailio publishes as its DMARC. */
export type DMARC = "reject" | "quarantine" | "none";

/** How a domain's SPF ends: what it says about mail from servers it does not name. */
export type SPF = "-all" | "~all" | "?all";

/** How a record compares with what DNS serves. */
export type DNSStatus = "ok" | "missing" | "different" | "several" | "failed";

/** A DNS record a domain should have, and how it was last found. */
export type DNSRecord = {
  type: string;
  name: string;
  data: string;
  /** False for MX: set outside mailio, and only checked. */
  managed: boolean;
  /** Null until the first check. */
  status: DNSStatus | null;
  /** What DNS served, when it is not what is wanted. */
  found: string[];
  /** Why the lookup failed, for status "failed". */
  error: string | null;
};

/**
 * The defaults every domain follows unless it has its own. A null relay is built-in, straight to
 * each recipient's server.
 */
export type Settings = {
  unknown: DefaultUnknown;
  dmarc: DMARC;
  spf: SPF;
  relay_id: string | null;
  /** The largest message an account takes, sends or stores, in bytes. */
  max_message_bytes: number;
  /** How long Trash and Junk keep a message, in days; 0 keeps it forever. */
  trash_days: number;
  junk_days: number;
};

/** A domain's relay that is not one of the list: straight to each recipient's server. */
export const BUILT_IN = "builtin";
/** An account's Sending that sends nothing: it only receives. */
export const NO_SEND = "none";

/** A domain. Each of its own settings is null where it follows the default. */
export type Domain = {
  id: string;
  name: string;
  unknown: Unknown | null;
  /** Who gets the catch-all's mail, set exactly when unknown is "forward" or "junk". */
  unknown_account_id: string | null;
  dmarc: DMARC | null;
  spf: SPF | null;
  /** BUILT_IN, a relay's id, or null for the default. */
  relay: string | null;
  /** Its own largest message in bytes, or null for the default's. */
  max_message_bytes: number | null;
  /** Its accounts' Trash and Junk days, 0 forever, or null for the default's. */
  trash_days: number | null;
  junk_days: number | null;
  records: DNSRecord[];
  /** When its records were last checked; null for not yet. */
  dns_checked_at: number | null;
  created_at: number;
};

/**
 * A domain's settings as its dialog saves them: "", 0, or for days null, returns one to the
 * default.
 */
export type DomainChange = {
  unknown?: Unknown | "";
  unknown_account_id?: string | null;
  dmarc?: DMARC | "";
  spf?: SPF | "";
  relay?: string;
  max_message_bytes?: number;
  trash_days?: number | null;
  junk_days?: number | null;
};

export type MailStatus = {
  host: string;
  dns_api: boolean;
  /** A staging run: Let's Encrypt, the DNS API and the DNS record checks are off. */
  staging: boolean;
  certificate: { issuer: "self" | "letsencrypt"; not_after: number } | null;
  /** How publishing the records through the DNS API last went, null before the first try. */
  published: Try | null;
  /** How renewing the certificate through it last went, null before the first try. */
  renewed: Try | null;
  /** What is known about the mail ports, null when the mail server is not running. */
  ports: PortsStatus | null;
};

/** One check's answer, in a few words. */
export type PortOutcome = { ok: boolean; text: string };

/**
 * Each mail port: when a public address last reached it, null if none has since `since`, and the
 * last check, from here (mailio dialing its own name) and from outside (check-host.net, or
 * Globalping when it cannot answer), null before the first. outbound is port 25 going out, which built-in sending needs.
 */
export type PortsStatus = {
  since: number;
  inbound: {
    port: number;
    seen: number | null;
    own: PortOutcome | null;
    outside: PortOutcome | null;
  }[];
  outbound: PortOutcome | null;
  checked_at: number | null;
};

/** A background job's last try: when, and its error, null for one that worked. */
export type Try = { at: number; error: string | null };

export type Security = "starttls" | "implicit";

/**
 * A relay as the server shows it: never the password, only whether there is one. Its label is
 * unique.
 */
export type Relay = {
  id: string;
  label: string;
  host: string;
  port: number;
  security: Security;
  username: string;
  has_password: boolean;
};

/** A relay as a form sends it. An empty password keeps the stored one. */
export type RelayInput = {
  label: string;
  host: string;
  port: number;
  security: Security;
  username: string;
  password: string;
};

export type Queued = {
  id: number;
  /** The message, which may go to several recipients, each a row. */
  message_id: number;
  sender: string;
  recipient: string;
  attempts: number;
  last_error: string;
  next_at: number;
  created_at: number;
  /** When a held message is sent, as its sender asked; null for one sent at once. */
  release_at: number | null;
};

/** What an account does with mail sent to it. */
export type Incoming = "keep" | "reject" | "forward";

/**
 * One of an account's logins, without its password: only the hash is kept. The login is the
 * address, tagged for every credential but the default.
 */
export type Credential = {
  id: string;
  label: string;
  login: string;
  created_at: number;
  last_used_at: number | null;
};

/** A credential with its password, as the one answer that makes or replaces it carries it. */
export type MadeCredential = Credential & { password: string };

/**
 * An address mail is delivered to, and the credentials that sign in as it. Never signs in here.
 * An alias has no credentials or mailboxes: its mail goes to forward_account_id, which can send
 * as it.
 */
export type Account = {
  id: string;
  kind: "account" | "alias";
  address: string;
  domain_id: string;
  incoming: Incoming;
  /** Who gets the mail, set exactly when incoming is "forward". */
  forward_account_id: string | null;
  /** Its own largest message in bytes, or null for its domain's. */
  max_message_bytes: number | null;
  /** BUILT_IN, a relay's id, NO_SEND, or null for its domain's. */
  relay: string | null;
  /**
   * The account whatever it sends leaves as, from that one's address and through its relay, or
   * null for itself.
   */
  send_as_account_id: string | null;
  /** Its Trash and Junk days, 0 forever, or null for its domain's. */
  trash_days: number | null;
  junk_days: number | null;
  credentials: Credential[];
  /** How many messages its mailboxes hold, and their bytes as received. */
  messages: number;
  bytes: number;
  created_at: number;
};

/**
 * An account's settings as its dialog saves them: "", 0, or for days null, returns one to its
 * domain's.
 */
export type AccountChange = {
  incoming?: Incoming;
  /** Who gets the mail when it forwards, and null otherwise. */
  forward_account_id?: string | null;
  max_message_bytes?: number;
  relay?: string;
  /** The account to send as, or "" for itself; not with a relay. */
  send_as_account_id?: string;
  trash_days?: number | null;
  junk_days?: number | null;
};

/**
 * Somebody who signs in here: a name, not an address, and never an account. One without a
 * password is locked out, until they use a reset's link.
 */
export type Admin = {
  id: string;
  name: string;
  created_at: number;
  has_password: boolean;
};

/**
 * A link somebody sets an admin's password from: an invitation, which makes its admin when used,
 * or a reset, for an admin who exists. name is who it is for, "" when the invitee chooses; by is
 * who made it, "" from the command line.
 */
export type Invitation = {
  id: string;
  kind: "invitation" | "reset";
  name: string;
  by: string;
  created_at: number;
  expires_at: number;
};

/** An invitation just made, with its link, which no list carries. */
export type Made = Invitation & { link: string };

export const getMe = () => request<Admin>("/api/me");

export const signIn = (name: string, password: string) =>
  request<void>("/api/session", {
    method: "POST",
    body: { name, password },
  });

export const signOut = () =>
  request<void>("/api/session", { method: "DELETE" });

export const checkAdminLink = (token: string) =>
  request<{ expires_at: number }>("/api/admin-link/check", {
    method: "POST",
    body: { token },
  });

export const spendAdminLink = (token: string, name: string, password: string) =>
  request<void>("/api/admin-link", {
    method: "POST",
    body: { token, name, password },
  });

export const getMail = () => request<MailStatus>("/api/mail");

/** Checks every mail port now, from here and from outside, and outbound 25. */
export const checkPorts = () =>
  request<PortsStatus>("/api/ports/check", { method: "POST" });

export const getSettings = () => request<Settings>("/api/settings");

export const setSettings = (settings: Settings) =>
  request<Settings>("/api/settings", { method: "PUT", body: settings });

export const listDomains = () => request<Domain[]>("/api/domains");

export const createDomain = (name: string) =>
  request<Domain>("/api/domains", { method: "POST", body: { name } });

export const updateDomain = (id: string, change: DomainChange) =>
  request<Domain>(`/api/domains/${id}`, { method: "PATCH", body: change });

/** Looks up the domain's records now, rather than at the next round. */
export const checkDomain = (id: string) =>
  request<Domain>(`/api/domains/${id}/check`, { method: "POST" });

export const deleteDomain = (id: string) =>
  request<void>(`/api/domains/${id}`, { method: "DELETE" });

export const listAccounts = () => request<Account[]>("/api/accounts");

/** Makes an account from its address; its default credential's password is generated. */
export const createAccount = (address: string) =>
  request<Account & { password: string }>("/api/accounts", {
    method: "POST",
    body: { address },
  });

/** Makes an alias of an account, which has no password. */
export const createAlias = (address: string, aliasOf: string) =>
  request<Account>("/api/accounts", {
    method: "POST",
    body: { address, alias_of: aliasOf },
  });

export const updateAccount = (id: string, change: AccountChange) =>
  request<Account>(`/api/accounts/${id}`, { method: "PATCH", body: change });

/** Deletes every message in the account's mailboxes; the mailboxes stay. */
export const clearMail = (id: string) =>
  request<Account>(`/api/accounts/${id}/mail`, { method: "DELETE" });

/** Takes a held message out of the queue, for all its recipients, and out of its sender's Scheduled. */
export const cancelHeld = (messageID: number) =>
  request<void>(`/api/queue/${messageID}`, { method: "DELETE" });

export const deleteAccount = (id: string) =>
  request<void>(`/api/accounts/${id}`, { method: "DELETE" });

/**
 * Adds a credential with the password given, or a generated one for "". The answer is the one
 * place it is shown.
 */
export const addCredential = (
  accountID: string,
  label: string,
  password: string,
) =>
  request<MadeCredential>(`/api/accounts/${accountID}/credentials`, {
    method: "POST",
    body: { label, password },
  });

/** Replaces a credential's password, keeping its login: the one given, or generated for "". */
export const resetCredential = (
  accountID: string,
  id: string,
  password: string,
) =>
  request<MadeCredential>(
    `/api/accounts/${accountID}/credentials/${id}/reset`,
    { method: "POST", body: { password } },
  );

/** Gives a credential another label; its login and password stay. */
export const renameCredential = (
  accountID: string,
  id: string,
  label: string,
) =>
  request<Credential>(`/api/accounts/${accountID}/credentials/${id}`, {
    method: "PATCH",
    body: { label },
  });

export const deleteCredential = (accountID: string, id: string) =>
  request<void>(`/api/accounts/${accountID}/credentials/${id}`, {
    method: "DELETE",
  });

export const listAdmins = () => request<Admin[]>("/api/admins");

export const listInvitations = () => request<Invitation[]>("/api/invitations");

/** A link letting somebody in as an admin, under name, or "" for one they choose. */
export const invite = (name: string) =>
  request<Made>("/api/invitations", { method: "POST", body: { name } });

/** Takes another admin's password away, signs them out, and makes a link to set a new one. */
export const resetAdmin = (id: string) =>
  request<Made>(`/api/admins/${id}/reset`, { method: "POST" });

/** Kills a link; a reset's admin stays locked out. */
export const revokeInvitation = (id: string) =>
  request<void>(`/api/invitations/${id}`, { method: "DELETE" });

export const checkInvitation = (token: string) =>
  request<Pick<Invitation, "kind" | "name" | "expires_at">>(
    "/api/invitation/check",
    { method: "POST", body: { token } },
  );

/** Spends a link; name is read only when the link has none. */
export const acceptInvitation = (
  token: string,
  name: string,
  password: string,
) =>
  request<void>("/api/invitation", {
    method: "POST",
    body: { token, name, password },
  });

/** The signed-in admin's own password, the current one first. Other sessions are signed out. */
export const changePassword = (current: string, password: string) =>
  request<void>("/api/me/password", {
    method: "PUT",
    body: { current, password },
  });

/** One place the signed-in admin is signed in: device is a guess, user_agent what it is from. */
export type Session = {
  id: string;
  current: boolean;
  created_at: number;
  last_seen_at: number;
  expires_at: number;
  /** Where it was last used from. */
  ip: string;
  device: string;
  user_agent: string;
};

export const listSessions = () => request<Session[]>("/api/sessions");

export const revokeSession = (id: string) =>
  request<void>(`/api/sessions/${id}`, { method: "DELETE" });

export const revokeOtherSessions = () =>
  request<void>("/api/sessions", { method: "DELETE" });

export const deleteAdmin = (id: string) =>
  request<void>(`/api/admins/${id}`, { method: "DELETE" });

export const listRelays = () => request<Relay[]>("/api/relays");

export const createRelay = (relay: RelayInput) =>
  request<Relay>("/api/relays", { method: "POST", body: relay });

export const updateRelay = (id: string, relay: RelayInput) =>
  request<Relay>(`/api/relays/${id}`, { method: "PUT", body: relay });

export const deleteRelay = (id: string) =>
  request<void>(`/api/relays/${id}`, { method: "DELETE" });

/** Sends a test message through a relay now; a refusal is the relay's own words. */
export const testRelay = (id: string, from: string, to: string) =>
  request<void>(`/api/relays/${id}/test`, {
    method: "POST",
    body: { from, to },
  });

export const listQueue = () => request<Queued[]>("/api/queue");

export const retryQueue = () =>
  request<void>("/api/queue/retry", { method: "POST" });
