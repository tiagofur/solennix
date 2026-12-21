import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { BrowserRouter } from 'react-router-dom';
import { Login } from './Login';
import { useAuth } from '../contexts/AuthContext';
import { useTheme } from '../hooks/useTheme';
import { api, ApiHttpError } from '../lib/api';

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof import('../lib/api')>('../lib/api');
  return {
    ...actual,
    api: {
      post: vi.fn(),
    },
  };
});

vi.mock('../contexts/AuthContext', () => ({
  useAuth: vi.fn(),
}));

vi.mock('../hooks/useTheme', () => ({
  useTheme: vi.fn(),
}));

const renderLogin = () =>
  render(
    <BrowserRouter>
      <Login />
    </BrowserRouter>
  );

describe('Login', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    (useAuth as any).mockReturnValue({ checkAuth: vi.fn() });
    (useTheme as any).mockReturnValue({ theme: 'light', toggleTheme: vi.fn() });
  });

  it('renders the form', () => {
    renderLogin();
    expect(screen.getByLabelText(/correo|email/i, { selector: 'input' })).toBeInTheDocument();
    expect(screen.getByLabelText(/contraseña/i, { selector: 'input' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i })).toBeInTheDocument();
  });

  it('shows validation errors', async () => {
    renderLogin();
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));
    await waitFor(() => {
      expect(screen.getByText(/email inválido/i)).toBeInTheDocument();
    });
  });

  it('submits credentials', async () => {
    (api.post as any).mockResolvedValue({ tokens: { access_token: 'token' } });
    renderLogin();

    fireEvent.change(screen.getByLabelText(/correo|email/i, { selector: 'input' }), { target: { value: 'test@example.com' } });
    fireEvent.change(screen.getByLabelText(/contraseña/i, { selector: 'input' }), { target: { value: 'password' } });
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));

    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/auth/login', {
        email: 'test@example.com',
        password: 'password',
      });
    });
  });

  it('handles API error response', async () => {
    (api.post as any).mockRejectedValue(new Error('Credenciales incorrectas'));
    renderLogin();

    fireEvent.change(screen.getByLabelText(/correo|email/i, { selector: 'input' }), { target: { value: 'test@example.com' } });
    fireEvent.change(screen.getByLabelText(/contraseña/i, { selector: 'input' }), { target: { value: 'password' } });
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(/Credenciales incorrectas/i);
    });
  });

  it('shows verification notice and can resend the link', async () => {
    (api.post as any)
      .mockRejectedValueOnce(new ApiHttpError('Debes verificar tu correo antes de iniciar sesión', 403, '/auth/login'))
      .mockResolvedValueOnce({});

    renderLogin();

    fireEvent.change(screen.getByLabelText(/correo|email/i, { selector: 'input' }), { target: { value: 'pending@example.com' } });
    fireEvent.change(screen.getByLabelText(/contraseña/i, { selector: 'input' }), { target: { value: 'password' } });
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));

    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent(/verify your email|verificar tu correo/i);
    });

    fireEvent.click(screen.getByRole('button', { name: /reenviar enlace de verificación|resend verification link/i }));

    await waitFor(() => {
      expect(api.post).toHaveBeenLastCalledWith('/auth/verify-email/resend', {
        email: 'pending@example.com',
      });
    });
  });

  it('shows the review request form instead of the verification notice for a blocked account (#367)', async () => {
    (api.post as any).mockRejectedValueOnce(
      new ApiHttpError('Account is blocked', 403, '/auth/login', {
        error: 'Account is blocked',
        code: 'account_blocked',
        unlock_request_token: 'unlock-token',
      }),
    );
    renderLogin();

    fireEvent.change(screen.getByLabelText(/correo|email/i, { selector: 'input' }), { target: { value: 'blocked@example.com' } });
    fireEvent.change(screen.getByLabelText(/contraseña/i, { selector: 'input' }), { target: { value: 'password' } });
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));

    expect(await screen.findByTestId('unlock-request-panel')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /reenviar enlace de verificación|resend verification link/i })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: /solicitar revisión|request a review/i })).toBeInTheDocument();
  });

  it('shows a plain error for a blocked account without an unlock token', async () => {
    (api.post as any).mockRejectedValueOnce(
      new ApiHttpError('Account is blocked', 403, '/auth/login', { error: 'Account is blocked', code: 'account_blocked' }),
    );
    renderLogin();

    fireEvent.change(screen.getByLabelText(/correo|email/i, { selector: 'input' }), { target: { value: 'blocked@example.com' } });
    fireEvent.change(screen.getByLabelText(/contraseña/i, { selector: 'input' }), { target: { value: 'password' } });
    fireEvent.click(screen.getByRole('button', { name: /ingresar|iniciar sesión|login\.submit/i }));

    expect(await screen.findByText('Account is blocked')).toBeInTheDocument();
    expect(screen.queryByTestId('unlock-request-panel')).not.toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('toggles theme from header button', () => {
    const toggleTheme = vi.fn();
    (useTheme as any).mockReturnValue({ theme: 'light', toggleTheme });

    renderLogin();
    fireEvent.click(screen.getByLabelText('Cambiar a modo oscuro'));
    expect(toggleTheme).toHaveBeenCalled();
  });

  it('renders dark theme toggle state', () => {
    (useTheme as any).mockReturnValue({ theme: 'dark', toggleTheme: vi.fn() });

    renderLogin();
    expect(screen.getByLabelText('Cambiar a modo claro')).toBeInTheDocument();
  });
});
