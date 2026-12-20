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
  invitation_unavailable: "Este convite não está mais disponível: já foi usado ou foi cancelado. Peça um novo convite a quem administra a sua organização.",
  invitation_expired: "Este convite expirou. Peça um novo convite a quem administra a sua organização.",
  email_code_invalid: "Código incorreto. Confira o código mais recente no seu e-mail ou peça outro.",
  email_code_not_active: "O código do e-mail expirou ou já foi usado. Peça um novo código.",
  email_proof_invalid: "A confirmação do e-mail expirou. Confirme o e-mail de novo para continuar.",
  account_not_set_up: "A conta ainda não foi preparada. Confirme o e-mail de novo para continuar.",
  authenticator_code_invalid: "Código do autenticador incorreto. Confira o código mais recente no aplicativo e tente de novo.",
  account_exists: "Este e-mail já tem uma conta. Peça um novo convite a quem administra a sua organização.",
  platform_admin_cannot_be_member: "Esta conta administra a plataforma e não pode entrar em uma organização. Use outro e-mail.",
  invalid_name: "Informe o seu nome completo, sem deixar o campo vazio.",
  invalid_job_title: "Informe o seu cargo, sem deixar o campo vazio.",
  unknown_second_factor: "Escolha como deseja receber o código de verificação.",
  existing_login_refused: "Senha ou código incorretos. Use a senha e o código da sua conta atual.",
  already_member: "Você já faz parte desta organização. Entre com a sua conta.",
  password_too_short: "A senha precisa ter pelo menos 8 caracteres.",
  password_too_long: "A senha pode ter no máximo 128 caracteres.",
  password_too_well_known: "Essa senha é muito comum. Escolha outra, mais difícil de adivinhar.",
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
  invitation: {
    title: "Convite",
    invitedTo: "Você foi convidado para",
    organization: "Organização",
    department: "Departamento",
    role: "Função",
    invitedBy: "Convidado por",
    expiresAt: "Válido até",
    emailStepHint: "Para começar, vamos enviar um código de 6 dígitos para o e-mail que recebeu este convite.",
    sendCode: "Enviar código por e-mail",
    codeHint: "Digite o código de 6 dígitos que enviamos para o seu e-mail. Ele vale por 10 minutos.",
    code: "Código de 6 dígitos",
    codeRequired: "Informe o código de 6 dígitos.",
    confirmCode: "Confirmar e-mail",
    resendCode: "Enviar outro código",
    profileHint: "Informe seus dados e crie uma senha de 8 a 128 caracteres.",
    existingHint: "Você já tem uma conta. Confirme a sua senha atual e o código do seu segundo fator para entrar nesta organização.",
    name: "Nome completo",
    jobTitle: "Cargo",
    password: "Senha",
    nameRequired: "Informe o seu nome completo.",
    jobTitleRequired: "Informe o seu cargo.",
    passwordRequired: "Informe a senha.",
    factorLabel: "Como deseja confirmar o seu login?",
    factorAuthenticator: "Aplicativo autenticador",
    factorEmail: "Código enviado por e-mail",
    existingCode: "Código do segundo fator (6 dígitos)",
    createAccount: "Continuar",
    join: "Entrar na organização",
    authenticatorHint: "Abra um aplicativo autenticador, escaneie o QR code e digite o código de 6 dígitos que ele mostrar.",
    qrLabel: "QR code para o aplicativo autenticador",
    manualKeyHint: "Sem câmera? Digite esta chave no aplicativo:",
    finish: "Concluir",
    doneTitle: "Tudo pronto",
    doneBody: "Seu convite foi aceito. Entre com o seu e-mail, a senha e o código de verificação.",
    goToLogin: "Ir para o login",
    unavailableTitle: "Convite indisponível",
    startOver: "Começar de novo",
    roles: {
      organization_admin: "Administrador da organização",
      organization_auditor: "Auditor da organização",
      department_manager: "Gestor do departamento",
      collaborator: "Colaborador",
      department_reader: "Leitor do departamento",
    } as Readonly<Record<string, string>>,
  },
} as const;
