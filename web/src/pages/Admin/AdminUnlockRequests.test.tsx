import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@tests/customRender";
import { MemoryRouter } from "react-router-dom";
import { AdminUnlockRequests } from "./AdminUnlockRequests";
import { unlockRequestService, type AdminUnlockRequest } from "@/services/unlockRequestService";
import { ApiHttpError } from "@/lib/api";

vi.mock("@/services/unlockRequestService", () => ({
  unlockRequestService: { list: vi.fn(), approve: vi.fn(), reject: vi.fn() },
}));

const addToast = vi.fn();
vi.mock("@/hooks/useToast", () => ({
  useToast: (selector?: (s: { addToast: typeof addToast }) => unknown) => {
    const state = { addToast };
    return selector ? selector(state) : state;
  },
}));

const mocked = vi.mocked(unlockRequestService);

const request = (overrides: Partial<AdminUnlockRequest> = {}): AdminUnlockRequest => ({
  id: "req-1",
  user_id: "user-1",
  reason: "Uso Solennix para mi negocio de banquetes.",
  status: "pending_review",
  created_at: "2026-12-20T10:00:00Z",
  user_email: "blocked@test.dev",
  user_name: "Banquetes Lupita",
  account_status: "blocked",
  blocked_reason: "spam reportado",
  ...overrides,
});

const renderPage = () =>
  render(
    <MemoryRouter>
      <AdminUnlockRequests />
    </MemoryRouter>,
  );

describe("AdminUnlockRequests", () => {
  beforeEach(() => vi.clearAllMocks());

  it("lists pending requests with the user's and the internal reason", async () => {
    mocked.list.mockResolvedValue([request()]);
    renderPage();

    expect(await screen.findByText("Banquetes Lupita")).toBeInTheDocument();
    expect(screen.getByText("Uso Solennix para mi negocio de banquetes.")).toBeInTheDocument();
    expect(screen.getByText("spam reportado")).toBeInTheDocument();
    expect(mocked.list).toHaveBeenCalledWith("pending_review");
  });

  it("approves with trimmed notes after confirming", async () => {
    mocked.list.mockResolvedValue([request()]);
    mocked.approve.mockResolvedValue(request({ status: "approved" }));
    renderPage();

    fireEvent.click(await screen.findByTestId("approve-req-1"));
    fireEvent.change(screen.getByTestId("unlock-notes"), { target: { value: "  verificado por teléfono " } });
    fireEvent.click(screen.getByTestId("unlock-confirm"));

    await waitFor(() => expect(mocked.approve).toHaveBeenCalledWith("req-1", "verificado por teléfono"));
    expect(addToast).toHaveBeenCalledWith(expect.any(String), "success");
  });

  it("rejects without notes", async () => {
    mocked.list.mockResolvedValue([request()]);
    mocked.reject.mockResolvedValue(request({ status: "rejected" }));
    renderPage();

    fireEvent.click(await screen.findByTestId("reject-req-1"));
    fireEvent.click(screen.getByTestId("unlock-confirm"));

    await waitFor(() => expect(mocked.reject).toHaveBeenCalledWith("req-1", undefined));
  });

  it("explains a request someone else already reviewed", async () => {
    mocked.list.mockResolvedValue([request()]);
    mocked.approve.mockRejectedValue(new ApiHttpError("already", 409, "/admin/unlock-requests/req-1/approve"));
    renderPage();

    fireEvent.click(await screen.findByTestId("approve-req-1"));
    fireEvent.click(screen.getByTestId("unlock-confirm"));

    await waitFor(() =>
      expect(addToast).toHaveBeenCalledWith(expect.stringMatching(/ya revisó|already reviewed/i), "error"),
    );
  });

  it("switches the status filter and hides actions on reviewed requests", async () => {
    mocked.list.mockResolvedValueOnce([]).mockResolvedValueOnce([
      request({ status: "approved", reviewed_at: "2026-12-21T10:00:00Z", review_notes: "ok" }),
    ]);
    renderPage();

    fireEvent.click(await screen.findByRole("tab", { name: /aprobadas|approved/i }));

    expect(await screen.findByText("Banquetes Lupita")).toBeInTheDocument();
    expect(mocked.list).toHaveBeenLastCalledWith("approved");
    expect(screen.queryByTestId("approve-req-1")).not.toBeInTheDocument();
  });
});
