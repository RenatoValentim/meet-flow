import type { SeedApi } from "./apiClient.ts";
import type { FreshCodes } from "./freshCodes.ts";
import { seedMeetings } from "./meetings.ts";
import { codeIn, invitationTokenIn, type Mailbox } from "./mailbox.ts";
import type { AccountKind, SeedAccount, SeedState } from "./state.ts";
import { secretFromAuthenticatorUri } from "./totp.ts";

export const password = "a sturdy passphrase 42";
const concurrency = 4;
const poolSizes: Record<Exclude<AccountKind, "admin">, number> = { member: 10, multi: 4, emailcode: 3 };

export interface SeedDependencies {
  api: SeedApi;
  apiUrl: string;
  mailbox: Mailbox;
  codes: FreshCodes;
  platformAdmin: { email: string; password: string; totpSecret: string };
  log: (line: string) => void;
}

interface Session {
  token: string;
}

interface PendingAccount {
  account: SeedAccount;
  token: string;
}

async function inChunks<T>(items: T[], work: (item: T) => Promise<void>): Promise<void> {
  for (let start = 0; start < items.length; start += concurrency) {
    await Promise.all(items.slice(start, start + concurrency).map(work));
  }
}

class Seeding {
  private readonly dependencies: SeedDependencies;
    constructor(dependencies: SeedDependencies) {
    this.dependencies = dependencies;
  }

  private get api(): SeedApi {
    return this.dependencies.api;
  }

  private async logIn(email: string, secret: string): Promise<Session> {
    const attempt = await this.api.call<{ login_attempt_token: string }>("POST", "/login", { body: { email, password } });
    const code = await this.dependencies.codes.next(secret);
    const session = await this.api.call<{ session_token: string }>("POST", "/login/second-factor", {
      bearer: attempt.login_attempt_token,
      body: { code },
    });
    return { token: session.session_token };
  }

  private async emailProof(email: string, token: string): Promise<{ proof: string; hasLogin: boolean }> {
    const { mailbox } = this.dependencies;
    const before = await mailbox.count(email);
    await this.api.call("POST", `/invitations/${token}/email-code`);
    const code = codeIn(await mailbox.newest(email, before));
    const confirmed = await this.api.call<{ proof_token: string; has_login: boolean }>(
      "POST",
      `/invitations/${token}/email-code/confirmation`,
      { body: { code } },
    );
    return { proof: confirmed.proof_token, hasLogin: confirmed.has_login };
  }

  private async invitationToken(email: string, before: number): Promise<string> {
    return invitationTokenIn(await this.dependencies.mailbox.newest(email, before));
  }

  async acceptWithAccount(account: SeedAccount, token: string): Promise<void> {
    const { codes } = this.dependencies;
    const { proof } = await this.emailProof(account.email, token);
    const emailFactor = account.kind === "emailcode";
    const factor = emailFactor ? "email_code" : "authenticator_app";
    const created = await this.api.call<{ authenticator_uri?: string }>("POST", `/invitations/${token}/account`, {
      bearer: proof,
      body: { name: account.name, job_title: "Seed", password, second_factor: factor },
    });
    let code = "";
    if (!emailFactor) {
      const secret = secretFromAuthenticatorUri(created.authenticator_uri ?? "");
      account.totpSecret = secret;
      code = await codes.next(secret);
    }
    await this.api.call("POST", `/invitations/${token}/acceptance`, { bearer: proof, body: { code } });
  }

  private async acceptWithLogin(account: SeedAccount, token: string): Promise<void> {
    const { proof } = await this.emailProof(account.email, token);
    const secret = account.totpSecret;
    if (secret === null) {
      throw new Error("only authenticator accounts join a second Organization");
    }
    const code = await this.dependencies.codes.next(secret);
    await this.api.call("POST", `/invitations/${token}/membership`, {
      bearer: proof,
      body: { name: account.name, job_title: "Seed", password, code },
    });
  }

  private async inviteAdmin(session: Session, organizationId: string, email: string): Promise<string> {
    const before = await this.dependencies.mailbox.count(email);
    await this.api.call("POST", `/organizations/${organizationId}/first-admin-invitation`, {
      bearer: session.token,
      body: { email },
    });
    return this.invitationToken(email, before);
  }

  async inviteMember(session: Session, organizationId: string, departmentId: string, email: string): Promise<string> {
    const before = await this.dependencies.mailbox.count(email);
    await this.api.call("POST", `/organizations/${organizationId}/invitations`, {
      bearer: session.token,
      body: { email, department_id: departmentId, role: "collaborator" },
    });
    return this.invitationToken(email, before);
  }

  async run(): Promise<SeedState> {
    const { platformAdmin, log, apiUrl } = this.dependencies;
    log("platform admin signs in");
    const platform = await this.logIn(platformAdmin.email, platformAdmin.totpSecret);

    const organizations = {
      alfa: { name: "Prefeitura Alfa" },
      beta: { name: "Câmara Beta" },
    };
    const created: Record<string, { id: string; name: string; departmentId: string }> = {};
    const admins: Record<string, SeedAccount> = {};
    const adminTokens: Record<string, string> = {};
    for (const [key, organization] of Object.entries(organizations)) {
      const { id } = await this.api.call<{ id: string }>("POST", "/organizations", {
        bearer: platform.token,
        body: { name: organization.name, time_zone: "America/Sao_Paulo", contact_email: `contato-${key}@seed.example` },
      });
      created[key] = { id, name: organization.name, departmentId: "" };
      admins[key] = {
        kind: "admin",
        email: `admin-${key}@seed.example`,
        password,
        name: `Admin ${key}`,
        totpSecret: null,
        organizations: [key],
      };
      adminTokens[key] = await this.inviteAdmin(platform, id, `admin-${key}@seed.example`);
    }

    log("first admins accept their invitations");
    await Promise.all(
      Object.entries(admins).map(async ([key, admin]) => {
        await this.acceptWithAccount(admin, adminTokens[key] ?? "");
      }),
    );

    log("admins sign in and create a Department each");
    const sessions: Record<string, Session> = {};
    await Promise.all(
      Object.entries(admins).map(async ([key, admin]) => {
        const session = await this.logIn(admin.email, admin.totpSecret ?? "");
        sessions[key] = session;
        const organization = created[key];
        if (organization === undefined) {
          return;
        }
        const department = await this.api.call<{ id: string }>("POST", `/organizations/${organization.id}/departments`, {
          bearer: session.token,
          body: { name: "Comercial", code: "COM" },
        });
        organization.departmentId = department.id;
      }),
    );

    const accounts: SeedAccount[] = [];
    for (const [kind, size] of Object.entries(poolSizes) as [Exclude<AccountKind, "admin">, number][]) {
      for (let index = 1; index <= size; index += 1) {
        accounts.push({
          kind,
          email: `${kind}-${index}@seed.example`,
          password,
          name: `${kind} ${index}`,
          totpSecret: null,
          organizations: kind === "multi" ? ["alfa", "beta"] : ["alfa"],
        });
      }
    }

    log(`inviting ${accounts.length} people to Alfa`);
    const alfa = created["alfa"];
    const alfaSession = sessions["alfa"];
    if (alfa === undefined || alfaSession === undefined) {
      throw new Error("the Alfa Organization was not created");
    }
    const pending: PendingAccount[] = [];
    await inChunks(accounts, async (account) => {
      pending.push({ account, token: await this.inviteMember(alfaSession, alfa.id, alfa.departmentId, account.email) });
    });

    log("they accept");
    await inChunks(pending, ({ account, token }) => this.acceptWithAccount(account, token));

    const multi = accounts.filter((account) => account.kind === "multi");
    log(`inviting ${multi.length} people to Beta as well`);
    const beta = created["beta"];
    const betaSession = sessions["beta"];
    if (beta === undefined || betaSession === undefined) {
      throw new Error("the Beta Organization was not created");
    }
    const second: PendingAccount[] = [];
    await inChunks(multi, async (account) => {
      second.push({ account, token: await this.inviteMember(betaSession, beta.id, beta.departmentId, account.email) });
    });
    await inChunks(second, ({ account, token }) => this.acceptWithLogin(account, token));

    log("an organizer records a meeting");
    const organizer = accounts.find((account) => account.kind === "member");
    if (organizer === undefined || organizer.totpSecret === null) {
      throw new Error("no seeded member can organize meetings");
    }
    const organizerSession = await this.logIn(organizer.email, organizer.totpSecret);
    const meetings = await seedMeetings(this.api, apiUrl, {
      organizationId: alfa.id,
      departmentId: alfa.departmentId,
      adminToken: alfaSession.token,
      organizerToken: organizerSession.token,
      organizerEmail: organizer.email,
    });

    return {
      apiUrl,
      organizations: created,
      meetings,
      platformAdmin,
      accounts: [...Object.values(admins), ...accounts].map((account) => ({ ...account })),
    };
  }
}

/** Creates two Organizations with a Department each, and pools of members through the public API. */
export function seedDatabase(dependencies: SeedDependencies): Promise<SeedState> {
  return new Seeding(dependencies).run();
}

/** A new account in an Organization, invited by its admin and accepted through the public API, so a test owns its email. */
export async function provisionMember(
  dependencies: SeedDependencies,
  invitation: { adminToken: string; organization: { id: string; departmentId: string }; account: SeedAccount },
): Promise<void> {
  const seeding = new Seeding(dependencies);
  const { organization, account } = invitation;
  const token = await seeding.inviteMember({ token: invitation.adminToken }, organization.id, organization.departmentId, account.email);
  await seeding.acceptWithAccount(account, token);
}
