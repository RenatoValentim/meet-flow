export interface Organization {
  id: string;
  name: string;
}

export interface Session {
  expires_at: string;
  active_organization_id?: string;
  organizations: Organization[];
}

export type SecondFactor = "authenticator_app" | "email_code";

export interface LoginAttempt {
  login_attempt_token: string;
  expires_at: string;
  second_factor: SecondFactor;
}

export const sessionQueryKey = ["session"] as const;
