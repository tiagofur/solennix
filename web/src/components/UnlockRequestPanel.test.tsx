import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { UnlockRequestPanel } from "./UnlockRequestPanel";
import { api, ApiHttpError } from "../lib/api";

vi.mock("../lib/api", async () => {
  const actual = await vi.importActual<typeof import("../lib/api")>("../lib/api");
  return { ...actual, api: { post: vi.fn() } };
});

const REASON = "Uso Solennix para mi negocio de banquetes, no envié spam.";

const openAndFill = (reason: string) => {
  fireEvent.click(screen.getByRole("button", { name: /solicitar revisión|request a review/i }));
  fireEvent.change(screen.getByRole("textbox"), { target: { value: reason } });
};

const submitButton = () => screen.getByRole("button", { name: /enviar solicitud|send request/i });

describe("UnlockRequestPanel", () => {
  beforeEach(() => vi.clearAllMocks());

  it("sends the trimmed reason with the token", async () => {
    (api.post as any).mockResolvedValue({ id: "r1", status: "pending_review" });
    render(<UnlockRequestPanel token="tok" />);

    openAndFill(`  ${REASON}  `);
    fireEvent.click(submitButton());

    await waitFor(() =>
      expect(api.post).toHaveBeenCalledWith("/auth/unlock-request", { token: "tok", reason: REASON }),
    );
    expect(await screen.findByTestId("unlock-request-outcome")).toHaveTextContent(/24 a 72 horas|24 to 72 hours/i);
  });

  it("keeps submit disabled until the reason has 20 characters", () => {
    render(<UnlockRequestPanel token="tok" />);
    openAndFill("muy corto");
    expect(submitButton()).toBeDisabled();
    fireEvent.change(screen.getByRole("textbox"), { target: { value: REASON } });
    expect(submitButton()).toBeEnabled();
  });

  it.each([
    ["already_pending", /ya tienes una solicitud|already have a request/i],
    ["account_not_blocked", /ya no está bloqueada|no longer blocked/i],
    ["invalid_token", /inicia sesión de nuevo para continuar|sign in again to continue/i],
  ])("maps %s to a final message", async (code, text) => {
    (api.post as any).mockRejectedValue(new ApiHttpError("x", 409, "/auth/unlock-request", { error: "x", code }));
    render(<UnlockRequestPanel token="tok" />);

    openAndFill(REASON);
    fireEvent.click(submitButton());

    expect(await screen.findByTestId("unlock-request-outcome")).toHaveTextContent(text);
  });

  it("shows other errors inline and lets the user retry", async () => {
    (api.post as any).mockRejectedValue(new Error("Too many requests"));
    render(<UnlockRequestPanel token="tok" />);

    openAndFill(REASON);
    fireEvent.click(submitButton());

    expect(await screen.findByText(/too many requests/i)).toBeInTheDocument();
    expect(submitButton()).toBeEnabled();
  });
});
