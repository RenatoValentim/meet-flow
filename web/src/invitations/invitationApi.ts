import type { SecondFactor } from "../auth/sessionApi.ts";

export interface InvitationView {
  organization_name: string;
  department_name?: string;
  role: string;
  invited_by: string;
  expires_at: string;
}

export interface EmailProof {
  proof_token: string;
  has_login: boolean;
}

export interface AccountCreated {
  second_factor: SecondFactor;
  authenticator_uri?: string;
}

export interface Profile {
  name: string;
  jobTitle: string;
  password: string;
}

export const invitationPath = (token: string): string => `/invitations/${encodeURIComponent(token)}`;
export const invitationQueryKey = (token: string) => ["invitation", token] as const;

/** The base32 secret inside an `otpauth://` URI, for typing into an authenticator app by hand. */
export function manualKeyOf(authenticatorUri: string): string {
  try {
    return new URL(authenticatorUri).searchParams.get("secret") ?? "";
  } catch {
    return "";
  }
}
