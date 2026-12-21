import React, { Suspense } from "react";
import { Routes, Route, Navigate, useParams, useLocation } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import { ReactQueryDevtools } from "@tanstack/react-query-devtools";
import { queryClient } from "@/lib/queryClient";
import { AuthProvider } from "@/contexts/AuthContext";
import { ThemeProvider } from "@/contexts/ThemeContext";
import { Layout } from "@/components/Layout";
import { ProtectedRoute } from "@/components/ProtectedRoute";
import { AssistantRoute, TeamPortalGuard } from "@/pages/Assistant/AssistantRoute";
import { AdminRoute } from "@/components/AdminRoute";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { logError } from "@/lib/errorHandler";

// ── Lazy-loaded pages (code-split per route) ──
const Landing = React.lazy(() => import("@/pages/Landing").then((m) => ({ default: m.Landing })));
const Login = React.lazy(() => import("@/pages/Login").then((m) => ({ default: m.Login })));
const Register = React.lazy(() => import("@/pages/Register").then((m) => ({ default: m.Register })));
const ForgotPassword = React.lazy(() => import("@/pages/ForgotPassword").then((m) => ({ default: m.ForgotPassword })));
const ResetPassword = React.lazy(() => import("@/pages/ResetPassword").then((m) => ({ default: m.ResetPassword })));
const VerifyEmail = React.lazy(() => import("@/pages/VerifyEmail").then((m) => ({ default: m.VerifyEmail })));
const EmailUnsubscribe = React.lazy(() => import("@/pages/EmailUnsubscribe").then((m) => ({ default: m.EmailUnsubscribe })));
const TeamInviteAccept = React.lazy(() => import("@/pages/TeamInviteAccept").then((m) => ({ default: m.TeamInviteAccept })));
const About = React.lazy(() => import("@/pages/About").then((m) => ({ default: m.About })));
const Privacy = React.lazy(() => import("@/pages/Privacy").then((m) => ({ default: m.Privacy })));
const Terms = React.lazy(() => import("@/pages/Terms").then((m) => ({ default: m.Terms })));
const AccountDeletion = React.lazy(() => import("@/pages/AccountDeletion").then((m) => ({ default: m.AccountDeletion })));
const Changelog = React.lazy(() => import("@/pages/Changelog").then((m) => ({ default: m.Changelog })));
const Help = React.lazy(() => import("@/pages/Help").then((m) => ({ default: m.Help })));
const ManualIndex = React.lazy(() =>
  import("@/pages/Help/ManualIndex").then((m) => ({ default: m.ManualIndex })),
);
const ManualArticle = React.lazy(() =>
  import("@/pages/Help/ManualArticle").then((m) => ({ default: m.ManualArticle })),
);
const NotFound = React.lazy(() => import("@/pages/NotFound").then((m) => ({ default: m.NotFound })));

const Dashboard = React.lazy(() => import("@/pages/Dashboard").then((m) => ({ default: m.Dashboard })));
const SearchPage = React.lazy(() => import("@/pages/Search").then((m) => ({ default: m.SearchPage })));
const Settings = React.lazy(() => import("@/pages/Settings").then((m) => ({ default: m.Settings })));
const Pricing = React.lazy(() => import("@/pages/Pricing").then((m) => ({ default: m.Pricing })));

const EventList = React.lazy(() => import("@/pages/Events/EventList").then((m) => ({ default: m.EventList })));
const EventForm = React.lazy(() => import("@/pages/Events/EventForm").then((m) => ({ default: m.EventForm })));
const EventSummary = React.lazy(() => import("@/pages/Events/EventSummary").then((m) => ({ default: m.EventSummary })));

const ClientList = React.lazy(() => import("@/pages/Clients/ClientList").then((m) => ({ default: m.ClientList })));
const ClientForm = React.lazy(() => import("@/pages/Clients/ClientForm").then((m) => ({ default: m.ClientForm })));
const ClientDetails = React.lazy(() => import("@/pages/Clients/ClientDetails").then((m) => ({ default: m.ClientDetails })));

const StaffList = React.lazy(() => import("@/pages/Staff/StaffList").then((m) => ({ default: m.StaffList })));
const StaffForm = React.lazy(() => import("@/pages/Staff/StaffForm").then((m) => ({ default: m.StaffForm })));
const StaffDetails = React.lazy(() => import("@/pages/Staff/StaffDetails").then((m) => ({ default: m.StaffDetails })));
const StaffTeamList = React.lazy(() => import("@/pages/Staff/Teams/StaffTeamList").then((m) => ({ default: m.StaffTeamList })));
const StaffTeamForm = React.lazy(() => import("@/pages/Staff/Teams/StaffTeamForm").then((m) => ({ default: m.StaffTeamForm })));
const StaffTeamDetails = React.lazy(() => import("@/pages/Staff/Teams/StaffTeamDetails").then((m) => ({ default: m.StaffTeamDetails })));

const ProductList = React.lazy(() => import("@/pages/Products/ProductList").then((m) => ({ default: m.ProductList })));
const ProductForm = React.lazy(() => import("@/pages/Products/ProductForm").then((m) => ({ default: m.ProductForm })));
const ProductDetails = React.lazy(() => import("@/pages/Products/ProductDetails").then((m) => ({ default: m.ProductDetails })));

const InventoryList = React.lazy(() => import("@/pages/Inventory/InventoryList").then((m) => ({ default: m.InventoryList })));
const InventoryForm = React.lazy(() => import("@/pages/Inventory/InventoryForm").then((m) => ({ default: m.InventoryForm })));
const InventoryDetails = React.lazy(() => import("@/pages/Inventory/InventoryDetails").then((m) => ({ default: m.InventoryDetails })));

const QuickQuotePage = React.lazy(() => import("@/pages/QuickQuote/QuickQuotePage").then((m) => ({ default: m.QuickQuotePage })));
const ClientPortalPage = React.lazy(() => import("@/pages/ClientPortal/ClientPortalPage").then((m) => ({ default: m.ClientPortalPage })));
const PublicReviewPage = React.lazy(() => import("@/pages/PublicReview/PublicReviewPage").then((m) => ({ default: m.PublicReviewPage })));
const PublicProfilePage = React.lazy(() => import("@/pages/PublicProfile/PublicProfilePage").then((m) => ({ default: m.PublicProfilePage })));
const ProveedoresPage = React.lazy(() => import("@/pages/Proveedores/ProveedoresPage").then((m) => ({ default: m.ProveedoresPage })));
const PublicRequestLinkPage = React.lazy(() =>
  import("@/pages/PublicRequest/PublicRequestLinkPage").then((m) => ({
    default: m.PublicRequestLinkPage,
  })),
);
const PublicRequestStatusPage = React.lazy(() =>
  import("@/pages/PublicRequest/PublicRequestStatusPage").then((m) => ({
    default: m.PublicRequestStatusPage,
  })),
);
const RequestsInboxPage = React.lazy(() =>
  import("@/pages/Requests/RequestsInboxPage").then((m) => ({
    default: m.RequestsInboxPage,
  })),
);
const InboundAnalyticsPage = React.lazy(() =>
  import("@/pages/Inbound/InboundAnalyticsPage").then((m) => ({
    default: m.InboundAnalyticsPage,
  })),
);

const EventFormLinksPage = React.lazy(() => import("@/pages/EventForms/EventFormLinksPage").then((m) => ({ default: m.EventFormLinksPage })));
const PaymentInboxPage = React.lazy(() => import("@/pages/Payments/PaymentInboxPage").then((m) => ({ default: m.PaymentInboxPage })));
const ReviewsPage = React.lazy(() => import("@/pages/Reviews/ReviewsPage").then((m) => ({ default: m.ReviewsPage })));
const TeamMemberEventsPage = React.lazy(() => import("@/pages/TeamMember/TeamEventsPage").then((m) => ({ default: m.TeamEventsPage })));
const TeamMemberCalendarPage = React.lazy(() => import("@/pages/TeamMember/TeamCalendarPage").then((m) => ({ default: m.TeamCalendarPage })));
const AssistantAgendaPage = React.lazy(() => import("@/pages/Assistant/AssistantAgendaPage").then((m) => ({ default: m.AssistantAgendaPage })));
const AssistantStaffPage = React.lazy(() => import("@/pages/Assistant/AssistantStaffPage").then((m) => ({ default: m.AssistantStaffPage })));

const AdminDashboard = React.lazy(() => import("@/pages/Admin/AdminDashboard").then((m) => ({ default: m.AdminDashboard })));
const AdminUsers = React.lazy(() => import("@/pages/Admin/AdminUsers").then((m) => ({ default: m.AdminUsers })));
const AdminUserDetails = React.lazy(() => import("@/pages/Admin/AdminUserDetails").then((m) => ({ default: m.AdminUserDetails })));
const AdminUnlockRequests = React.lazy(() => import("@/pages/Admin/AdminUnlockRequests").then((m) => ({ default: m.AdminUnlockRequests })));
const AdminListingModeration = React.lazy(() =>
  import("@/pages/Admin/AdminListingModeration").then((m) => ({
    default: m.AdminListingModeration,
  })),
);

import { useTranslation } from "react-i18next";

// ── Loading fallback ──
function PageFallback() {
  const { t } = useTranslation(["common"]);
  return (
    <div className="flex justify-center items-center h-64 animate-fade-in" role="status" aria-live="polite">
      <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary" aria-hidden="true" />
      <span className="sr-only">{t("common:action.loading")}</span>
    </div>
  );
}

/** Legacy `/form/:token` → unified `/s/:token` (Solicitudes link form). */
function LegacyFormTokenRedirect() {
  const { token } = useParams<{ token: string }>();
  return <Navigate to={`/s/${token ?? ""}`} replace />;
}

/** Legacy `/proveedores` → `/providers` (preserves filters in the query string). */
function LegacyProveedoresRedirect() {
  const location = useLocation();
  return <Navigate to={{ pathname: "/providers", search: location.search }} replace />;
}

function App() {
  return (
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <AuthProvider>
          <ErrorBoundary onError={(error) => logError('React ErrorBoundary', error)}>
          <Suspense fallback={<PageFallback />}>
            <Routes>
              <Route path="/" element={<Landing />} />
              <Route path="/login" element={<Login />} />
              <Route path="/forgot-password" element={<ForgotPassword />} />
              <Route path="/reset-password" element={<ResetPassword />} />
              <Route path="/verify-email" element={<VerifyEmail />} />
              <Route path="/email/unsubscribe" element={<EmailUnsubscribe />} />
              <Route path="/team-invite" element={<TeamInviteAccept />} />
              <Route path="/team-invite/accept" element={<TeamInviteAccept />} />
              <Route path="/register" element={<Register />} />
              <Route path="/about" element={<About />} />
              <Route path="/privacy" element={<Privacy />} />
              <Route path="/terms" element={<Terms />} />
              <Route path="/changelog" element={<Changelog />} />
              <Route path="/help/changelog" element={<Changelog />} />
              <Route path="/help/manual/:slug" element={<ManualArticle />} />
              <Route path="/help/manual" element={<ManualIndex />} />
              <Route path="/help" element={<Help />} />
              <Route path="/eliminar-cuenta" element={<AccountDeletion />} />
              {/* Legacy EFL URL → unified Solicitudes link form */}
              <Route path="/form/:token" element={<LegacyFormTokenRedirect />} />
              <Route path="/s/:token" element={<PublicRequestLinkPage />} />
              <Route path="/client/:token" element={<ClientPortalPage />} />
              <Route path="/organizer/review/:token" element={<PublicReviewPage />} />
              {/* v2.0 public directory (#1117) — inbound tooling, NG1 ratified */}
              <Route path="/providers" element={<ProveedoresPage />} />
              {/* Legacy path: SPA fallback (nginx 301 in production preserves query string) */}
              <Route path="/proveedores" element={<LegacyProveedoresRedirect />} />
              <Route path="/u/:slug" element={<PublicProfilePage />} />
              <Route path="/solicitud/:id" element={<PublicRequestStatusPage />} />

              <Route
                element={
                  <ProtectedRoute allowTeamMember={false}>
                    <Layout />
                  </ProtectedRoute>
                }
              >
                <Route path="/dashboard" element={<Dashboard />} />
                <Route path="/search" element={<SearchPage />} />

                <Route path="/calendar" element={<Navigate to="/events?view=calendar" replace />} />
                <Route path="/cotizacion-rapida" element={<QuickQuotePage />} />
                <Route path="/events" element={<EventList />} />
                <Route path="/events/new" element={<EventForm />} />
                <Route path="/events/:id/edit" element={<EventForm />} />
                <Route path="/events/:id/summary" element={<EventSummary />} />

                <Route path="/clients" element={<ClientList />} />
                <Route path="/clients/new" element={<ClientForm />} />
                <Route path="/clients/:id" element={<ClientDetails />} />
                <Route path="/clients/:id/edit" element={<ClientForm />} />
                <Route path="/staff" element={<StaffList />} />
                <Route path="/staff/teams" element={<StaffTeamList />} />
                <Route path="/staff/teams/new" element={<StaffTeamForm />} />
                <Route path="/staff/teams/:id" element={<StaffTeamDetails />} />
                <Route path="/staff/teams/:id/edit" element={<StaffTeamForm />} />
                <Route path="/staff/new" element={<StaffForm />} />
                <Route path="/staff/:id" element={<StaffDetails />} />
                <Route path="/staff/:id/edit" element={<StaffForm />} />

                <Route path="/products" element={<ProductList />} />
                <Route path="/products/new" element={<ProductForm />} />
                <Route path="/products/:id" element={<ProductDetails />} />
                <Route path="/products/:id/edit" element={<ProductForm />} />

                <Route path="/inventory" element={<InventoryList />} />
                <Route path="/inventory/new" element={<InventoryForm />} />
                <Route path="/inventory/:id" element={<InventoryDetails />} />
                <Route path="/inventory/:id/edit" element={<InventoryForm />} />

                <Route path="/event-forms" element={<EventFormLinksPage />} />
                <Route path="/payments/inbox" element={<PaymentInboxPage />} />
                <Route path="/requests" element={<RequestsInboxPage />} />
                <Route path="/inbound" element={<InboundAnalyticsPage />} />
                <Route path="/reviews" element={<ReviewsPage />} />
                <Route path="/settings" element={<Settings />} />

                <Route path="/admin" element={<AdminRoute><AdminDashboard /></AdminRoute>} />
                <Route path="/admin/users" element={<AdminRoute><AdminUsers /></AdminRoute>} />
                <Route path="/admin/users/:id" element={<AdminRoute><AdminUserDetails /></AdminRoute>} />
                <Route path="/admin/listing-moderation" element={<AdminRoute><AdminListingModeration /></AdminRoute>} />
                <Route path="/admin/unlock-requests" element={<AdminRoute><AdminUnlockRequests /></AdminRoute>} />
              </Route>

              <Route
                path="/team/work"
                element={
                  <ProtectedRoute>
                    <TeamPortalGuard>
                      <TeamMemberEventsPage />
                    </TeamPortalGuard>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/team/assignments"
                element={<Navigate to="/team/work" replace />}
              />
              <Route
                path="/team/events"
                element={<Navigate to="/team/work" replace />}
              />
              <Route
                path="/team/calendar"
                element={
                  <ProtectedRoute>
                    <TeamPortalGuard>
                      <TeamMemberCalendarPage />
                    </TeamPortalGuard>
                  </ProtectedRoute>
                }
              />
              <Route path="/team" element={<Navigate to="/team/work" replace />} />

              <Route
                path="/assistant"
                element={
                  <AssistantRoute>
                    <AssistantAgendaPage />
                  </AssistantRoute>
                }
              />
              <Route
                path="/assistant/events/:eventId"
                element={
                  <AssistantRoute>
                    <AssistantAgendaPage />
                  </AssistantRoute>
                }
              />
              <Route
                path="/assistant/staff"
                element={
                  <AssistantRoute>
                    <AssistantStaffPage />
                  </AssistantRoute>
                }
              />

              <Route path="/pricing" element={<ProtectedRoute><Pricing /></ProtectedRoute>} />
              <Route path="*" element={<NotFound />} />
            </Routes>
          </Suspense>
          </ErrorBoundary>
        </AuthProvider>
        {import.meta.env.DEV && <ReactQueryDevtools initialIsOpen={false} />}
      </QueryClientProvider>
    </ThemeProvider>
  );
}

export default App;
