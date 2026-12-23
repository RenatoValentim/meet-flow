import { describe, expect, it } from "vitest";
import { ApiError } from "./api/client.ts";
import { describeError } from "./messages.ts";

describe("describeError", () => {
  it.each([
    ["invalid_credentials", "E-mail ou senha incorretos. Confira os dados e tente de novo."],
    ["invalid_second_factor_code", "Código incorreto. Confira o código mais recente e tente de novo."],
    ["login_attempt_ended", "O tempo para confirmar o login acabou. Informe e-mail e senha de novo."],
    ["network_error", "Sem conexão com o servidor. Verifique sua internet e tente de novo."],
    ["unavailable", "O servidor não respondeu. Aguarde um instante e tente de novo."],
    ["origin_not_allowed", "O aplicativo precisa ser recarregado. Atualize a página e tente de novo."],
  ])("explains %s and says what to do next", (code, expected) => {
    expect(describeError(new ApiError(400, code))).toBe(expected);
  });

  it("tells how long to wait when the API limits attempts", () => {
    expect(describeError(new ApiError(429, "too_many_attempts", 90))).toBe(
      "Muitas tentativas. Aguarde 2 minutos e tente de novo.",
    );
    expect(describeError(new ApiError(429, "too_many_attempts", 30))).toBe(
      "Muitas tentativas. Aguarde 1 minuto e tente de novo.",
    );
    expect(describeError(new ApiError(429, "too_many_attempts"))).toBe(
      "Muitas tentativas. Aguarde alguns minutos e tente de novo.",
    );
  });

  it("falls back to a generic next step for codes it does not know", () => {
    expect(describeError(new ApiError(500, "something_new"))).toBe(
      "Algo deu errado. Tente de novo e, se continuar, avise quem administra a plataforma.",
    );
    expect(describeError(new Error("boom"))).toBe(
      "Algo deu errado. Tente de novo e, se continuar, avise quem administra a plataforma.",
    );
  });
});

describe("describeError for password recovery", () => {
  it("tells an expired or used link what to do next", () => {
    expect(describeError(new ApiError(410, "recovery_unavailable"))).toBe(
      "Este link não funciona mais: ele expirou ou já foi usado. Peça um novo link na tela de recuperação.",
    );
  });
});
