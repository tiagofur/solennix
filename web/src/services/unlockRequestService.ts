import { api } from "@/lib/api";
import type { components } from "@/types/api";

export type AdminUnlockRequest = components["schemas"]["AdminUnlockRequest"];
export type UnlockRequestStatus = components["schemas"]["UnlockRequestStatus"];

/** Admin review queue for blocked-account unlock requests (#367). */
export const unlockRequestService = {
  async list(status: UnlockRequestStatus = "pending_review"): Promise<AdminUnlockRequest[]> {
    const res = await api.get<{ data?: AdminUnlockRequest[] }>("/admin/unlock-requests", { status });
    return Array.isArray(res?.data) ? res.data : [];
  },

  async approve(id: string, notes?: string): Promise<AdminUnlockRequest> {
    return api.post<AdminUnlockRequest>(
      `/admin/unlock-requests/${encodeURIComponent(id)}/approve`,
      notes ? { notes } : {},
    );
  },

  async reject(id: string, notes?: string): Promise<AdminUnlockRequest> {
    return api.post<AdminUnlockRequest>(
      `/admin/unlock-requests/${encodeURIComponent(id)}/reject`,
      notes ? { notes } : {},
    );
  },
};
