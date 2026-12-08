// The signed-in user's own pending invitations (ADR-0016): found by their
// IdP-verified email, so signing in without the emailed link still shows them.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, path } from "./client";
import { homeKeys } from "./home";
import { keys } from "./hooks";
import type { Role } from "./types";

export interface MyInvitation {
  id: string;
  workspace_slug: string;
  workspace_name: string;
  role: Role;
  invited_by: string;
  expires_at: string;
}

export const myInvitationsKey = ["me", "invitations"] as const;

export const useMyInvitations = () =>
  useQuery({
    queryKey: myInvitationsKey,
    queryFn: () => api<{ invitations: MyInvitation[] }>("GET", "/me/invitations"),
    select: (d) => d.invitations,
  });

export const useAcceptMyInvitation = () => {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<{ workspace: string }>("POST", path`/me/invitations/${id}/accept`),
    onSettled: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: myInvitationsKey }),
        qc.invalidateQueries({ queryKey: keys.workspaces }),
        qc.invalidateQueries({ queryKey: homeKeys.all }),
      ]),
  });
};
