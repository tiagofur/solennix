import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import i18n from '@/i18n/config';

const mockPost = vi.fn();

vi.mock('../contexts/AuthContext', () => ({
  useAuth: () => ({ checkAuth: vi.fn() }),
}));

vi.mock('../lib/api', () => ({
  api: { post: (...args: unknown[]) => mockPost(...args) },
}));

describe('OAuth sign-up language', () => {
  beforeEach(() => {
    // The buttons read their client IDs when the module loads.
    vi.stubEnv('VITE_GOOGLE_CLIENT_ID', 'google-client');
    vi.stubEnv('VITE_APPLE_CLIENT_ID', 'apple-client');
    vi.stubGlobal('ResizeObserver', class {
      observe() {}
      disconnect() {}
    });
    vi.resetModules();
    vi.doMock('@/i18n/config', () => ({ default: i18n }));
    mockPost.mockResolvedValue({});
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it.each(['en', 'es'])('Google sends the language in use at sign-in (%s)', async (language) => {
    const initialize = vi.fn();
    vi.stubGlobal('google', { accounts: { id: { initialize, renderButton: vi.fn() } } });
    const { GoogleSignInButton } = await import('./GoogleSignInButton');
    render(<MemoryRouter><GoogleSignInButton /></MemoryRouter>);
    await waitFor(() => expect(initialize).toHaveBeenCalledTimes(1));

    // Google keeps the first callback, so a later language change must still count.
    await act(async () => { await i18n.changeLanguage(language); });
    await act(async () => {
      await initialize.mock.calls[0][0].callback({ credential: 'google-token' });
    });

    expect(mockPost).toHaveBeenCalledWith('/auth/google', {
      id_token: 'google-token',
      preferred_language: language,
    });
  });

  it.each(['en', 'es'])('Apple sends the interface language (%s)', async (language) => {
    vi.stubGlobal('AppleID', {
      auth: {
        init: vi.fn(),
        signIn: vi.fn().mockResolvedValue({ authorization: { id_token: 'apple-token' } }),
      },
    });
    await i18n.changeLanguage(language);
    const { AppleSignInButton } = await import('./AppleSignInButton');
    render(<MemoryRouter><AppleSignInButton /></MemoryRouter>);

    await act(async () => { fireEvent.click(screen.getByRole('button')); });

    expect(mockPost).toHaveBeenCalledWith('/auth/apple', {
      identity_token: 'apple-token',
      full_name: undefined,
      preferred_language: language,
    });
  });
});
