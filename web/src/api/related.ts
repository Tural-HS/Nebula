// Related projects (ADR-0122): the strip above a project's items and its
// admin correction in the project settings.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, path } from "./client";
import { keys } from "./hooks";

export interface RelatedProject {
  key: string;
  name: string;
  visibility: "workspace" | "private";
  /** The project the strip is shown on. */
  current: boolean;
}

export interface RelationSettings {
  /** Linked to this project directly by the setup (templates, rules, formulas). */
  auto: string[];
  /** Linked by hand: both projects' groups join. */
  added: string[];
  /** Never shown on this project's strip. */
  hidden: string[];
}

// Under keys.projects, so a rename, archive or visibility change refreshes them.
const relatedKey = (ws: string, project: string) => [...keys.projects(ws), project, "related"] as const;
const settingsKey = (ws: string, project: string) => [...keys.projects(ws), project, "related-settings"] as const;

export const useRelatedProjects = (ws: string, project: string) =>
  useQuery({
    queryKey: relatedKey(ws, project),
    queryFn: async () => (await api<{ projects: RelatedProject[] }>("GET", path`/workspaces/${ws}/projects/${project}/related`)).projects,
    staleTime: 5 * 60_000,
  });

export const useRelationSettings = (ws: string, project: string) =>
  useQuery({
    queryKey: settingsKey(ws, project),
    queryFn: () => api<RelationSettings>("GET", path`/workspaces/${ws}/projects/${project}/related/settings`),
  });

export function useSaveRelationSettings(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { added: string[]; hidden: string[] }) =>
      api<RelationSettings>("PUT", path`/workspaces/${ws}/projects/${project}/related/settings`, body),
    onSuccess: (data) => {
      qc.setQueryData(settingsKey(ws, project), data);
      // Additions change other projects' strips too.
      void qc.invalidateQueries({ queryKey: keys.projects(ws) });
    },
  });
}
