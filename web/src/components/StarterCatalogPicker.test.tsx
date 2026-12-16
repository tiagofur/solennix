import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@tests/customRender';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { StarterCatalogPicker } from './StarterCatalogPicker';

const mutate = vi.fn();
let catalogsState: any;

vi.mock('@/hooks/queries/useOnboardingQueries', () => ({
  useStarterCatalogs: () => catalogsState,
  useApplyStarterCatalog: () => ({ mutate, isPending: false }),
}));

const catalogs = {
  currency: 'MXN',
  prices_included: true,
  catalogs: [
    {
      vertical: 'catering',
      label: 'Banquetes y catering',
      description: 'Menús por persona',
      products: [{ name: 'Taquiza (por persona)', category: 'Menús', base_price: 220 }],
    },
    {
      vertical: 'decoration',
      label: 'Decoración',
      description: 'Centros de mesa',
      products: [{ name: 'Centro de mesa', category: 'Mesas', base_price: 350 }],
    },
  ],
};

const renderPicker = () =>
  render(
    <MemoryRouter>
      <StarterCatalogPicker />
    </MemoryRouter>,
  );

describe('StarterCatalogPicker', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    catalogsState = { data: catalogs, isLoading: false, isError: false };
  });

  it('requires choosing a vertical before loading the catalog', () => {
    renderPicker();
    expect(screen.getByRole('button', { name: 'Cargar este catálogo' })).toBeDisabled();
    expect(screen.queryByText('Taquiza (por persona)')).not.toBeInTheDocument();
  });

  it('previews the products of the chosen vertical and applies it', async () => {
    renderPicker();
    await userEvent.click(screen.getByRole('radio', { name: /Banquetes y catering/ }));

    expect(screen.getByRole('radio', { name: /Banquetes y catering/ })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByText('Taquiza (por persona)')).toBeInTheDocument();
    expect(screen.getByText(/precios son de referencia/)).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Cargar este catálogo' }));
    expect(mutate).toHaveBeenCalledWith('catering');
  });

  it('explains that products come without prices for non-MXN currencies', async () => {
    catalogsState = { data: { ...catalogs, currency: 'COP', prices_included: false }, isLoading: false, isError: false };
    renderPicker();
    await userEvent.click(screen.getByRole('radio', { name: /Decoración/ }));
    expect(screen.getByText(/se crean sin precio/)).toBeInTheDocument();
  });

  it('offers to skip and add own products', () => {
    renderPicker();
    expect(screen.getByRole('link', { name: 'Prefiero cargar mis productos' })).toHaveAttribute('href', '/products/new');
  });
});
