import { ApiError } from "./api/client.ts";

const genericError = "Algo deu errado. Tente de novo e, se continuar, avise quem administra a plataforma.";

const errorsByCode: Readonly<Record<string, string>> = {
  invalid_credentials: "E-mail ou senha incorretos. Confira os dados e tente de novo.",
  invalid_second_factor_code: "Código incorreto. Confira o código mais recente e tente de novo.",
  login_attempt_ended: "O tempo para confirmar o login acabou. Informe e-mail e senha de novo.",
  authentication_required: "Sua sessão terminou. Entre de novo.",
  organization_not_found: "Não foi possível abrir essa organização. Escolha outra da lista ou entre de novo.",
  network_error: "Sem conexão com o servidor. Verifique sua internet e tente de novo.",
  unavailable: "O servidor não respondeu. Aguarde um instante e tente de novo.",
  busy: "O servidor está ocupado. Aguarde um instante e tente de novo.",
  origin_not_allowed: "O aplicativo precisa ser recarregado. Atualize a página e tente de novo.",
};

function waitMessage(retryAfterSeconds: number | null): string {
  if (retryAfterSeconds === null) {
    return "Muitas tentativas. Aguarde alguns minutos e tente de novo.";
  }
  const minutes = Math.max(1, Math.ceil(retryAfterSeconds / 60));
  return `Muitas tentativas. Aguarde ${minutes} ${minutes === 1 ? "minuto" : "minutos"} e tente de novo.`;
}

/** Turns any failure into a Portuguese sentence that says what happened and what to do next. */
export function describeError(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return genericError;
  }
  if (error.code === "too_many_attempts") {
    return waitMessage(error.retryAfterSeconds);
  }
  return errorsByCode[error.code] ?? genericError;
}

export const messages = {
  appName: "Meet Flow",
  loading: "Carregando…",
  retry: "Tentar de novo",
  login: {
    title: "Entrar",
    credentialsHint: "Use o e-mail e a senha da sua conta.",
    email: "E-mail",
    password: "Senha",
    continue: "Continuar",
    authenticatorHint: "Abra o aplicativo autenticador e digite o código de 6 dígitos.",
    emailCodeHint: "Enviamos um código de 6 dígitos para o seu e-mail. Digite-o abaixo.",
    code: "Código de 6 dígitos",
    confirm: "Entrar",
    back: "Voltar",
    emailRequired: "Informe o seu e-mail.",
    passwordRequired: "Informe a sua senha.",
    codeRequired: "Informe o código de 6 dígitos.",
  },
  organizationChoice: {
    title: "Escolha a organização",
    hint: "Você faz parte de mais de uma organização. Escolha com qual deseja trabalhar agora.",
  },
  home: {
    title: "Início",
    organization: "Organização",
    empty: "Nenhuma reunião por aqui ainda.",
    noOrganization: "Sua conta não está ligada a nenhuma organização.",
    changeOrganization: "Trocar de organização",
  },
  signOut: {
    action: "Sair",
    confirmTitle: "Sair da conta?",
    confirmBody: "Você precisará entrar de novo com e-mail, senha e código.",
    cancel: "Cancelar",
    confirm: "Sair",
  },
} as const;
