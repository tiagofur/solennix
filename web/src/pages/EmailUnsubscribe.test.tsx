import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@tests/customRender";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { EmailUnsubscribe } from "./EmailUnsubscribe";
import { api } from "@/lib/api";

vi.mock("@/lib/api", () => ({
  api: { post: vi.fn() },
}));

const mockedPost = vi.mocked(api.post);

const renderAt = (search: string) =>
  render(
    <MemoryRouter initialEntries={[`/email/unsubscribe${search}`]}>
      <EmailUnsubscribe />
    </MemoryRouter>,
  );

describe("EmailUnsubscribe", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("does not unsubscribe until the user confirms", async () => {
    mockedPost.mockResolvedValue({ unsubscribed: true } as any);
    renderAt("?u=user-1&t=tok");

    expect(mockedPost).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Dejar de recibirlos" }));

    await waitFor(() => {
      expect(screen.getByText("Listo")).toBeInTheDocument();
    });
    expect(mockedPost).toHaveBeenCalledWith("/public/email/unsubscribe", { u: "user-1", t: "tok" });
  });

  it("shows an error for a link without token", () => {
    renderAt("?u=user-1");
    expect(screen.getByText("Enlace no válido")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("shows an error when the API rejects the link", async () => {
    mockedPost.mockRejectedValue(new Error("Invalid unsubscribe link"));
    renderAt("?u=user-1&t=bad");

    await userEvent.click(screen.getByRole("button", { name: "Dejar de recibirlos" }));
    await waitFor(() => {
      expect(screen.getByText("Enlace no válido")).toBeInTheDocument();
    });
  });
});
