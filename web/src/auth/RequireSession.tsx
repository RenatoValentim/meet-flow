import type { ReactNode } from "react";
import { Navigate, useLocation, useMatch } from "react-router-dom";
import { describeError } from "../messages.ts";
import { FailurePage, LoadingPage } from "../pages/StatusPage.tsx";
import { loginPath } from "./returnPath.ts";
import { useSession } from "./useSession.ts";

export const organizationPath = "/organization";

interface RequireSessionProps {
  path: string;
  children: ReactNode;
  needsActiveOrganization?: boolean;
}

/**
 * Shows its children only to a signed-in User. A visitor goes to the login page and comes back to the
 * same place afterwards; a member of several Organizations is first sent to choose one. Ionic keeps
 * earlier pages mounted, so it only redirects while `path` is the page on screen.
 */
export function RequireSession({ path, children, needsActiveOrganization = true }: RequireSessionProps) {
  const session = useSession();
  const location = useLocation();
  const onScreen = useMatch(path) !== null;
  const here = location.pathname + location.search;

  if (!onScreen) {
    return session.data ? <>{children}</> : null;
  }
  if (session.isPending) {
    return <LoadingPage />;
  }
  if (session.isError) {
    return <FailurePage text={describeError(session.error)} onRetry={() => void session.refetch()} />;
  }
  if (session.data === null) {
    return <Navigate to={`${loginPath}?next=${encodeURIComponent(here)}`} replace />;
  }
  const chooses = session.data.organizations.length > 1 && session.data.active_organization_id === undefined;
  if (needsActiveOrganization && chooses) {
    return <Navigate to={`${organizationPath}?next=${encodeURIComponent(here)}`} replace />;
  }
  return <>{children}</>;
}
