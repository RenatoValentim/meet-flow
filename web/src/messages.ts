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
  meeting_not_found: "Reunião não encontrada. Ela pode não existir ou você pode não ter acesso a ela.",
  invalid_meeting_title: "O título precisa ter de 1 a 200 caracteres.",
  invalid_meeting_agenda: "A pauta é longa demais.",
  access_denied: "Você não tem permissão para criar reuniões neste departamento.",
  department_inactive: "Este departamento está inativo. Escolha outro ou fale com quem administra a organização.",
  active_organization_required: "Escolha uma organização antes de continuar.",
  audio_expired: "O áudio desta reunião foi apagado ao fim do prazo de guarda. A reunião continua registrada.",
  audio_discarded: "O áudio desta reunião foi descartado por quem a organizou. A reunião continua registrada.",
  meeting_not_recorded: "O áudio só fica disponível quando a gravação termina por completo.",
  segment_not_found: "Este trecho de áudio não existe.",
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
  meetings: {
    title: "Reuniões",
    empty: "Nenhuma reunião por aqui ainda.",
    emptyHint: "Crie a primeira reunião para começar.",
    create: "Nova reunião",
    unscheduled: "Sem data marcada",
    newTitle: "Nova reunião",
    requirements: "Dê um título de 1 a 200 caracteres. O resto você pode preencher depois.",
    titleLabel: "Título",
    titleRequired: "Informe o título da reunião.",
    titleTooLong: "O título pode ter no máximo 200 caracteres.",
    departmentLabel: "Departamento",
    departmentRequired: "Escolha o departamento.",
    submit: "Criar reunião",
    cancel: "Cancelar",
    noDepartment: "Você não participa de nenhum departamento em que possa criar reuniões. Peça a quem administra a organização para incluir você como gestor ou colaborador.",
    detailsTitle: "Reunião",
    state: "Situação",
    scheduledFor: "Data",
    duration: "Duração gravada",
    noDuration: "Sem gravação",
    gaps: "Lacunas",
    noGaps: "Nenhuma lacuna",
    gapsExplanation: "Trechos sem áudio, contados a partir do início da gravação:",
    audio: "Áudio",
    confidential: "Reunião confidencial",
    agenda: "Pauta",
    back: "Voltar",
    notFound: "Reunião não encontrada. Ela pode não existir ou você pode não ter acesso a ela.",
    listen: "Ouvir",
    segment: "Trecho",
    preparing: "Preparando o áudio…",
    noAudioYet: "O áudio aparece aqui quando a gravação terminar.",
    recordedBy: "Gravada",
    incomplete: "A gravação está incompleta: faltam trechos de áudio.",
    statuses: {
      scheduled: "Agendada",
      recording: "Gravando",
      paused: "Em pausa",
      uploading: "Enviando áudio",
      recorded: "Gravada",
      cancelled: "Cancelada",
    },
    audioStates: {
      none: "Ainda sem áudio",
      available: "Disponível",
      expired: "Apagado ao fim do prazo de guarda",
      discarded: "Descartado por quem organizou a reunião",
    },
    audioAvailableUntil: "Disponível até",
  },
} as const;
