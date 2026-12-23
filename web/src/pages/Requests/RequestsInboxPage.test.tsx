import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { render } from "@tests/customRender";
import { RequestsInboxPage } from "./RequestsInboxPage";
import { organizerRequestsService } from "@/services/organizerRequestsService";

vi.mock("@/services/organizerRequestsService", () => ({
  organizerRequestsService: {
    list: vi.fn(),
    unreadCount: vi.fn(),
    get: vi.fn(),
    markRead: vi.fn(),
    respond: vi.fn(),
    decline: vi.fn(),
    requestInfo: vi.fn(),
    convertToEvent: vi.fn(),
  },
}));

vi.mock("@/services/requestLinkService", () => ({
  requestLinkService: {
    listLinks: vi.fn().mockResolvedValue([]),
    createLink: vi.fn(),
    revokeLink: vi.fn(),
  },
}));

vi.mock("@/hooks/useToast", () => ({
  useToast: (selector?: (s: { addToast: () => void }) => unknown) => {
    const state = { addToast: vi.fn() };
    return selector ? selector(state) : state;
  },
}));

describe("RequestsInboxPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [
        {
          id: "r1",
          contact_name: "María",
          contact_email: "m@example.com",
          event_type: "boda",
          status: "pending",
          is_read: false,
          created_at: "2026-08-01T12:00:00Z",
        },
      ],
      total: 1,
      page: 1,
      limit: 50,
      total_pages: 1,
    });
    vi.mocked(organizerRequestsService.unreadCount).mockResolvedValue(1);
  });

  it("renders title and request row", async () => {
    render(
      <MemoryRouter>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(screen.getByText("María")).toBeInTheDocument();
    });
    expect(screen.getByTestId("request-row-r1")).toBeInTheDocument();
    expect(screen.getByTestId("requests-status-filter")).toBeInTheDocument();
    expect(screen.getByTestId("requests-hub-tabs")).toBeInTheDocument();
  });

  it("shows empty state when no requests", async () => {
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [],
      total: 0,
      page: 1,
      limit: 50,
      total_pages: 0,
    });
    vi.mocked(organizerRequestsService.unreadCount).mockResolvedValue(0);
    render(
      <MemoryRouter>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(screen.getByText(/aún no hay solicitudes|no quote requests/i)).toBeInTheDocument();
    });
  });

  it("switches to Links tab and shows panel", async () => {
    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("requests-tab-links")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByTestId("requests-tab-links"));
    await waitFor(() => {
      expect(screen.getByTestId("request-links-panel")).toBeInTheDocument();
    });
  });

  it("opens Links tab from ?tab=links query", async () => {
    render(
      <MemoryRouter initialEntries={["/requests?tab=links"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("request-links-panel")).toBeInTheDocument();
    });
  });

  it("fetches page 2 when clicking pagination", async () => {
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [
        {
          id: "r1",
          contact_name: "María",
          contact_email: "m@example.com",
          event_type: "boda",
          status: "pending",
          is_read: true,
          created_at: "2026-08-01T12:00:00Z",
        },
      ],
      total: 60,
      page: 1,
      limit: 50,
      total_pages: 2,
    });
    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("request-row-r1")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole("button", { name: "Ir a la página 2" }));
    await waitFor(() => {
      expect(organizerRequestsService.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 2, limit: 50 }),
      );
    });
  });

  it("resets to page 1 when the status filter changes", async () => {
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [
        {
          id: "r1",
          contact_name: "María",
          contact_email: "m@example.com",
          event_type: "boda",
          status: "pending",
          is_read: true,
          created_at: "2026-08-01T12:00:00Z",
        },
      ],
      total: 60,
      page: 1,
      limit: 50,
      total_pages: 2,
    });
    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(organizerRequestsService.list).toHaveBeenCalled();
    });
    await waitFor(() => {
      expect(screen.getByTestId("request-row-r1")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole("button", { name: "Ir a la página 2" }));
    await waitFor(() => {
      expect(organizerRequestsService.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 2 }),
      );
    });
    fireEvent.change(screen.getByTestId("requests-status-filter"), {
      target: { value: "pending" },
    });
    await waitFor(() => {
      expect(organizerRequestsService.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, status: "pending" }),
      );
    });
  });

  it("shows conflict badge, conflict banner, quick reply links, and 1-click convert on pending request", async () => {
    const req = {
      id: "r-conflict",
      contact_name: "Ana",
      contact_email: "ana@example.com",
      contact_phone: "+52 55 1234 5678",
      event_type: "wedding",
      event_date: "2026-11-20",
      guest_count: 100,
      status: "pending" as const,
      is_read: false,
      created_at: "2026-08-01T12:00:00Z",
      services: [{ product_id: "p1", name: "Banquete", qty: 1 }],
      date_conflict: {
        events_count: 2,
        is_unavailable: true,
        unavailable_reason: "Vacaciones",
      },
    };
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [req],
      total: 1,
      page: 1,
      limit: 50,
      total_pages: 1,
    });
    vi.mocked(organizerRequestsService.get).mockResolvedValue({
      ...req,
      responses: [],
    });

    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("request-conflict-badge-r-conflict")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId("request-row-r-conflict"));

    await waitFor(() => {
      expect(screen.getByTestId("request-date-conflict-banner")).toBeInTheDocument();
    });
    expect(screen.getByTestId("request-date-conflict-banner")).toHaveTextContent("Vacaciones");
    expect(screen.getByTestId("action-convert")).toBeInTheDocument();
    expect(screen.getByTestId("action-whatsapp")).toHaveAttribute(
      "href",
      expect.stringContaining("https://wa.me/525512345678?text="),
    );
    expect(screen.getByTestId("action-email")).toHaveAttribute(
      "href",
      expect.stringContaining("mailto:ana@example.com?subject="),
    );
  });

  it("shows translated event types in the list, detail and quick replies", async () => {
    const base = {
      contact_email: "ana@example.com",
      contact_phone: "+52 55 1234 5678",
      status: "pending" as const,
      is_read: true,
      created_at: "2026-08-01T12:00:00Z",
    };
    const xv = { ...base, id: "r-xv", contact_name: "Ana", event_type: "xv_years" };
    const freeText = {
      ...base,
      id: "r-free",
      contact_name: "Luis",
      event_type: "Boda: jardín",
    };
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [xv, freeText],
      total: 2,
      page: 1,
      limit: 50,
      total_pages: 1,
    });
    vi.mocked(organizerRequestsService.get).mockResolvedValue({ ...xv, responses: [] });

    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );

    expect(await screen.findByTestId("request-row-r-xv")).toHaveTextContent("XV Años");
    expect(screen.getByTestId("request-row-r-free")).toHaveTextContent("Boda: jardín");
    expect(screen.queryByText("xv_years")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("request-row-r-xv"));
    expect(await screen.findByTestId("request-detail")).toHaveTextContent("XV Años");
    for (const action of ["action-whatsapp", "action-email"]) {
      const href = decodeURIComponent(screen.getByTestId(action).getAttribute("href") ?? "");
      expect(href).toContain("XV Años");
      expect(href).not.toContain("xv_years");
    }
  });

  it("asks for the missing date and guests before converting", async () => {
    const req = {
      id: "r-empty",
      contact_name: "Ana",
      contact_email: "ana@example.com",
      status: "pending" as const,
      is_read: true,
      created_at: "2026-08-01T12:00:00Z",
    };
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [req],
      total: 1,
      page: 1,
      limit: 50,
      total_pages: 1,
    });
    vi.mocked(organizerRequestsService.get).mockResolvedValue({
      ...req,
      responses: [],
    });
    vi.mocked(organizerRequestsService.convertToEvent).mockResolvedValue({
      event_id: "evt-1",
    });

    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByTestId("request-row-r-empty"));
    fireEvent.click(await screen.findByTestId("action-convert"));
    expect(organizerRequestsService.convertToEvent).not.toHaveBeenCalled();
    const submit = await screen.findByTestId("convert-submit");
    expect(submit).toBeDisabled();

    fireEvent.change(document.getElementById("convert-date")!, {
      target: { value: "2027-02-14" },
    });
    fireEvent.change(document.getElementById("convert-guests")!, {
      target: { value: "80" },
    });
    fireEvent.click(submit);
    await waitFor(() => {
      expect(organizerRequestsService.convertToEvent).toHaveBeenCalledWith(
        "r-empty",
        { event_date: "2027-02-14", guest_count: 80 },
      );
    });
  });

  it("shows view event button when request already has an event_id", async () => {
    const req = {
      id: "r-booked",
      contact_name: "Luis",
      contact_email: "luis@example.com",
      event_type: "corporate",
      status: "booked" as const,
      is_read: true,
      event_id: "evt-99",
      created_at: "2026-08-01T12:00:00Z",
    };
    vi.mocked(organizerRequestsService.list).mockResolvedValue({
      data: [req],
      total: 1,
      page: 1,
      limit: 50,
      total_pages: 1,
    });
    vi.mocked(organizerRequestsService.get).mockResolvedValue({
      ...req,
      responses: [],
    });

    render(
      <MemoryRouter initialEntries={["/requests"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("request-row-r-booked")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByTestId("request-row-r-booked"));
    await waitFor(() => {
      expect(screen.getByTestId("action-view-event")).toBeInTheDocument();
    });
  });

  it("shows event-type preset chips in create link dialog", async () => {
    const { requestLinkService } = await import("@/services/requestLinkService");
    vi.mocked(requestLinkService.createLink).mockResolvedValue({
      id: "lnk-1",
      token: "tok",
      label: "Boda",
      default_event_type: "wedding",
      status: "active",
      submit_mode: "auto_event",
      url: "https://solennix.com/s/tok",
    });

    render(
      <MemoryRouter initialEntries={["/requests?tab=links"]}>
        <RequestsInboxPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("request-links-create")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByTestId("request-links-create"));
    await waitFor(() => {
      expect(screen.getByTestId("request-link-preset-wedding")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByTestId("request-link-preset-wedding"));
    fireEvent.click(screen.getByTestId("request-links-create-confirm"));

    await waitFor(() => {
      expect(requestLinkService.createLink).toHaveBeenCalledWith(
        expect.objectContaining({
          default_event_type: "wedding",
          ttl_days: 14,
        }),
      );
    });
  });
});
