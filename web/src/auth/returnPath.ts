export const homePath = "/";
export const loginPath = "/login";

const internalOrigin = "https://app.invalid";
const deleteCharacter = 127;
const firstPrintableCharacter = 32;

function hasForbiddenCharacter(candidate: string): boolean {
  for (let index = 0; index < candidate.length; index += 1) {
    const code = candidate.charCodeAt(index);
    if (code < firstPrintableCharacter || code === deleteCharacter || candidate[index] === "\\") {
      return true;
    }
  }
  return false;
}

/**
 * Chooses where to send the User after sign in. Only paths inside this app are returned;
 * anything else, including the login page itself, becomes the home page (SES-10).
 */
export function safeReturnPath(candidate: string | null | undefined): string {
  if (!candidate || !candidate.startsWith("/") || hasForbiddenCharacter(candidate)) {
    return homePath;
  }
  const resolved = new URL(candidate, internalOrigin);
  if (resolved.origin !== internalOrigin || resolved.pathname.startsWith("//")) {
    return homePath;
  }
  if (resolved.pathname === loginPath || resolved.pathname.startsWith(`${loginPath}/`)) {
    return homePath;
  }
  return resolved.pathname + resolved.search + resolved.hash;
}
