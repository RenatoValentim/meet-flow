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
  recovery_unavailable: "Este link não funciona mais: ele expirou ou já foi usado. Peça um novo link na tela de recuperação.",
  password_too_short: "A senha precisa ter pelo menos 8 caracteres.",
  password_too_long: "A senha pode ter no máximo 128 caracteres.",
  password_too_well_known: "Essa senha é muito comum. Escolha outra, mais difícil de adivinhar.",
  admin_needs_authenticator: "Quem administra uma organização precisa usar um aplicativo autenticador. Escolha essa opção.",
  no_pending_authenticator: "Cadastre o aplicativo autenticador primeiro e depois digite o código que ele mostra.",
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
    forgotPassword: "Esqueci minha senha",
  },
  recovery: {
    requestTitle: "Recuperar a senha",
    requestHint: "Informe o e-mail da sua conta. Se ele puder entrar, enviaremos um link que vale por 30 minutos e funciona uma vez.",
    send: "Enviar link",
    sentTitle: "Confira o seu e-mail",
    sentBody: (email: string) =>
      `Se ${email} puder entrar, um link de recuperação está a caminho. Ele vale por 30 minutos e funciona uma vez. Veja também a caixa de spam.`,
    sendAgain: "Pedir outro link",
    backToLogin: "Voltar para entrar",
    linkTitle: "Nova senha",
    passwordRule: "Use de 8 a 128 caracteres.",
    newPassword: "Nova senha",
    passwordRequired: "Informe a nova senha.",
    passwordTooShort: "A senha precisa ter pelo menos 8 caracteres.",
    passwordTooLong: "A senha pode ter no máximo 128 caracteres.",
    authenticatorHint: "Digite o código de 6 dígitos que o seu aplicativo autenticador mostra agora.",
    emailCodeHint: "Digite o código de 6 dígitos que enviamos para o seu e-mail.",
    save: "Salvar nova senha",
    lostFactor: "Perdi o acesso ao meu autenticador",
    lostFactorTitle: "Trocar o segundo fator",
    lostFactorHint: "Escolha a nova senha e como vai receber o código daqui em diante. Quem administra uma organização precisa usar o aplicativo autenticador.",
    factorLabel: "Receber o código por",
    factorAuthenticator: "Aplicativo autenticador",
    factorEmail: "E-mail",
    continue: "Continuar",
    back: "Voltar",
    enrolTitle: "Cadastre o novo autenticador",
    enrolHint: "Abra o aplicativo autenticador, adicione uma conta com a chave abaixo e digite o código de 6 dígitos que ele mostrar.",
    enrolOpen: "Abrir no aplicativo autenticador",
    enrolKey: "Chave de configuração",
    code: "Código de 6 dígitos",
    codeRequired: "Informe o código de 6 dígitos.",
    confirm: "Confirmar",
    unavailableTitle: "Este link não funciona mais",
    unavailableBody: "Ele expirou ou já foi usado. Peça um novo link para continuar.",
    requestNew: "Pedir novo link",
    doneTitle: "Senha trocada",
    doneBody: "Entre com a nova senha. Enviamos um aviso para o seu e-mail.",
    doneFactorBody: "Entre com a nova senha e o novo segundo fator. Enviamos um aviso para o seu e-mail. Se você administra uma organização, os poderes de administrador voltam em 24 horas e os outros administradores foram avisados.",
    signIn: "Ir para entrar",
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
