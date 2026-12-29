import { useQuery } from "@tanstack/react-query";

import { pushState, type PushState } from "../lib/push";

export const pushKey = (me: string | undefined) => ["push", "state", me];

/** Whether this device gets the signed-in person's notifications. */
export function usePushState(me: string | undefined): PushState | undefined {
  return useQuery({ enabled: me !== undefined, queryKey: pushKey(me), queryFn: () => pushState(me ?? ""), staleTime: 0 }).data;
}
