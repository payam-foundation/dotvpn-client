/** Collapse soft line-wraps so mid-token breaks still match; keep spaces as delimiters. */
export function stripInviteNoise(text: string): string {
  return text.replace(/[\n\r]+/g, "");
}

/** First dv:// invite in raw text, or trimmed raw when none matches. */
export function extractInvite(raw: string): string {
  const m = /dv:\/\/[A-Za-z0-9_-]+/.exec(stripInviteNoise(raw));
  return m?.[0] ?? raw.trim();
}

/** First dvr:// URI in raw text, or trimmed raw when none matches. */
export function extractRelay(raw: string): string {
  const m = /dvr:\/\/[A-Za-z0-9_-]+/.exec(stripInviteNoise(raw));
  return m?.[0] ?? raw.trim();
}

export type InviteKind = "account" | "relay" | "unrecognized";

export type ClassifiedInvite =
  | { kind: "account"; uri: string }
  | { kind: "relay"; uri: string }
  | { kind: "unrecognized" };

/** Classify a QR/clipboard payload. Account wins if both patterns match. */
export function classifyInvitePayload(raw: string | null | undefined): ClassifiedInvite {
  if (raw == null || !raw.trim()) return { kind: "unrecognized" };
  const invite = /dv:\/\/[A-Za-z0-9_-]+/.exec(stripInviteNoise(raw))?.[0];
  if (invite) return { kind: "account", uri: invite };
  const relay = /dvr:\/\/[A-Za-z0-9_-]+/.exec(stripInviteNoise(raw))?.[0];
  if (relay) return { kind: "relay", uri: relay };
  return { kind: "unrecognized" };
}
