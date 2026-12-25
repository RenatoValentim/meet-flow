export interface Mailbox {
  count(recipient: string): Promise<number>;
  newest(recipient: string, after: number): Promise<string>;
}

interface MailpitSummary {
  ID: string;
}

const pollIntervalMs = 200;
const pollAttempts = 100;

/** Reads the mails the API sent from Mailpit's HTTP interface. */
export class MailpitMailbox implements Mailbox {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  private async messages(recipient: string): Promise<MailpitSummary[]> {
    const response = await fetch(`${this.baseUrl}/api/v1/search?query=${encodeURIComponent(`to:${recipient}`)}&limit=100`);
    if (!response.ok) {
      throw new Error(`Mailpit answered ${response.status}; is it running at ${this.baseUrl}?`);
    }
    return ((await response.json()) as { messages: MailpitSummary[] }).messages;
  }

  async count(recipient: string): Promise<number> {
    return (await this.messages(recipient)).length;
  }

  /** The text of the newest mail to the recipient, once more than `after` mails exist. */
  async newest(recipient: string, after: number): Promise<string> {
    for (let attempt = 0; attempt < pollAttempts; attempt += 1) {
      const messages = await this.messages(recipient);
      const newest = messages[0];
      if (messages.length > after && newest !== undefined) {
        const response = await fetch(`${this.baseUrl}/api/v1/message/${newest.ID}`);
        return ((await response.json()) as { Text: string }).Text;
      }
      await new Promise((resolve) => setTimeout(resolve, pollIntervalMs));
    }
    throw new Error(`no new mail to ${recipient}`);
  }
}

export function codeIn(text: string): string {
  const match = /código[^\d]*(\d{6})\b/.exec(text);
  if (match?.[1] === undefined) {
    throw new Error("the mail has no 6-digit code");
  }
  return match[1];
}

export function invitationTokenIn(text: string): string {
  const match = /\/invitations\/([A-Za-z0-9_-]+)/.exec(text);
  if (match?.[1] === undefined) {
    throw new Error("the mail has no invitation link");
  }
  return match[1];
}

export function recoveryTokenIn(text: string): string {
  const match = /\/password-recovery\/([A-Za-z0-9_-]+)/.exec(text);
  if (match?.[1] === undefined) {
    throw new Error("the mail has no recovery link");
  }
  return match[1];
}
