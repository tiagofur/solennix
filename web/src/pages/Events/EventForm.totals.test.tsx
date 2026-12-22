import { useFormContext } from 'react-hook-form';
import { render, screen, fireEvent, waitFor } from '@tests/customRender';
import { EventForm } from './EventForm';
import { eventService } from '../../services/eventService';
import { staffService } from '../../services/staffService';

/**
 * Saves an existing event against a fake server that applies the same rule as
 * the backend's UpdateEvent: a total_amount that does not match the lines
 * stored at that moment is rejected with 400.
 */
type Line = { quantity: number; unitPrice: number; discount?: number };
const server = vi.hoisted(() => ({
  event: {} as Record<string, any>,
  products: [] as any[],
  extras: [] as any[],
  calls: [] as { name: string; body?: Record<string, any> }[],
  paid: 0,
}));

const lineTotal = () => {
  const base =
    server.products.reduce((sum: number, p: Line) => sum + (p.unitPrice - (p.discount ?? 0)) * p.quantity, 0) +
    server.extras.reduce((sum: number, e: { price: number }) => sum + e.price, 0);
  const discounted = base - base * ((server.event.discount ?? 0) / 100);
  return discounted * (server.event.requires_invoice ? 1 + server.event.tax_rate / 100 : 1);
};

vi.mock('../../services/eventService', () => ({
  eventService: {
    getById: vi.fn(async () => ({ ...server.event })),
    getProducts: vi.fn(),
    getExtras: vi.fn(async () => server.extras),
    getEquipment: vi.fn(async () => []),
    getSupplies: vi.fn(async () => []),
    checkEquipmentConflicts: vi.fn(async () => []),
    getEquipmentSuggestions: vi.fn(async () => []),
    getSupplySuggestions: vi.fn(async () => []),
    create: vi.fn(),
    update: vi.fn(async (_id: string, body: Record<string, any>) => {
      server.calls.push({ name: 'event', body });
      const previous = server.event;
      server.event = { ...previous, ...body };
      const computed = lineTotal();
      const hasLines = server.products.length + server.extras.length > 0;
      if ('total_amount' in body && hasLines && Math.abs(body.total_amount - computed) > 0.01) {
        server.event = previous;
        throw new Error(
          `total_amount mismatch: client sent ${body.total_amount} but server computed ${computed} from line items`,
        );
      }
      if (body.status === 'completed' && server.paid < server.event.total_amount) {
        server.event = previous;
        throw new Error('No se puede completar');
      }
      return server.event;
    }),
    updateItems: vi.fn(async (_id: string, products: any[], extras: any[]) => {
      server.calls.push({ name: 'items' });
      server.products = products;
      server.extras = extras;
    }),
  },
}));
vi.mock('../../services/clientService', () => ({ clientService: { getAll: vi.fn(async () => []) } }));
vi.mock('../../services/productService', () => ({
  productService: {
    getAll: vi.fn(async () => [{ id: 'p1', name: 'Menú', base_price: 1000 }]),
    getIngredients: vi.fn(async () => []),
  },
}));
vi.mock('../../services/inventoryService', () => ({ inventoryService: { getAll: vi.fn(async () => []) } }));
vi.mock('../../services/staffService', () => ({
  staffService: { getAll: vi.fn(async () => []), getByEvent: vi.fn(async () => []) },
}));
vi.mock('../../services/unavailableDatesService', () => ({
  unavailableDatesService: { getDates: vi.fn(async () => []) },
}));
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ user: { id: 'user-1' } }) }));
vi.mock('../../contexts/AuthContext', () => ({ useAuth: () => ({ user: { id: 'user-1' } }) }));
vi.mock('../../hooks/usePlanLimits', () => ({
  usePlanLimits: () => ({ canCreateEvent: true, eventsThisMonth: 0, limit: 3, loading: false }),
}));
vi.mock('../../components/Breadcrumb', () => ({ Breadcrumb: () => null }));

vi.mock('./components/EventGeneralInfo', () => ({
  EventGeneralInfo: () => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <span>GENERAL</span>
        <span>STATUS {watch('status')}</span>
        <button type="button" onClick={() => setValue('status', 'completed')}>complete</button>
      </div>
    );
  },
}));
vi.mock('./components/EventEquipment', () => ({ EventEquipment: () => <div>EQUIPMENT</div> }));
vi.mock('./components/EventSupplies', () => ({ EventSupplies: () => null }));
vi.mock('./components/EventProducts', () => ({
  EventProducts: (props: any) => (
    <div>
      <span>PRODUCTS {props.selectedProducts.length}</span>
      <button type="button" onClick={() => props.onProductChange(0, 'quantity', 2)}>double</button>
      <button type="button" onClick={() => props.onRemoveProduct(0)}>remove</button>
    </div>
  ),
}));
vi.mock('./components/EventExtras', () => ({
  EventExtras: (props: any) => (
    <div>
      <span>EXTRAS {props.extras.length}</span>
      <button type="button" onClick={props.onAddExtra}>add extra</button>
      <button
        type="button"
        onClick={() => {
          props.onExtraChange(0, 'description', 'Flete');
          props.onExtraChange(0, 'price', 300);
        }}
      >
        fill extra
      </button>
    </div>
  ),
}));

const mockNavigate = vi.fn();
vi.mock('react-router-dom', async () => ({
  ...(await vi.importActual<any>('react-router-dom')),
  useNavigate: () => mockNavigate,
  useParams: () => ({ id: 'event-1' }),
  useSearchParams: () => [new URLSearchParams()],
  useLocation: () => ({ pathname: '/events/event-1/edit', search: '', hash: '', state: null, key: 'k' }),
}));

const goTo = async (marker: RegExp) => {
  fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
  await screen.findByText(marker);
};

const save = async () => {
  fireEvent.click(await screen.findByRole('button', { name: /Guardar Evento/i }));
  await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith('/events/event-1/summary'));
};

const storedProducts = async () =>
  server.products.map((p) => ({
    product_id: p.productId, quantity: p.quantity, unit_price: p.unitPrice, discount: p.discount ?? 0,
  })) as any;

describe('EventForm totals when editing', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(eventService.getProducts).mockImplementation(storedProducts);
    vi.mocked(eventService.getEquipment).mockResolvedValue([]);
    vi.mocked(staffService.getByEvent).mockResolvedValue([]);
    server.calls = [];
    server.paid = 0;
    server.extras = [];
    server.products = [{ productId: 'p1', quantity: 1, unitPrice: 1000, discount: 0 }];
    server.event = {
      id: 'event-1',
      client_id: '7b0f3c1e-3f43-4c1b-9a55-0d4a3c1b2a10',
      event_date: '2027-03-10',
      service_type: 'Boda',
      num_people: 100,
      status: 'quoted',
      discount: 0,
      discount_type: 'percent',
      requires_invoice: false,
      tax_rate: 16,
      tax_amount: 0,
      total_amount: 1000,
      location: 'Salón',
      city: 'CDMX',
    };
  });

  it('saves a changed product quantity', async () => {
    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 1/);
    fireEvent.click(screen.getByText('double'));
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    await save();

    expect(server.event.total_amount).toBe(2000);
    // Event data goes before the lines (the staff email sent on that call reads
    // the event date); status and totals go last, checked against the new lines.
    expect(server.calls.map((c) => c.name)).toEqual(['event', 'items', 'event']);
    for (const field of ['total_amount', 'tax_amount', 'status']) {
      expect(server.calls[0].body).not.toHaveProperty(field);
      expect(server.calls[2].body).toHaveProperty(field);
    }
  });

  it('keeps the new total when the server refuses to complete the event', async () => {
    server.paid = 1000;
    server.event = { ...server.event, status: 'confirmed' };
    render(<EventForm />);
    await screen.findByText('STATUS confirmed');
    fireEvent.click(screen.getByText('complete'));
    await screen.findByText('STATUS completed');
    await goTo(/PRODUCTS 1/);
    fireEvent.click(screen.getByText('double'));
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    fireEvent.click(await screen.findByRole('button', { name: /Guardar Evento/i }));

    expect(await screen.findByText(/No se puede completar/)).toBeInTheDocument();
    // The lines are already stored: with the old total the event would look paid.
    expect(server.event.total_amount).toBe(2000);
    expect(server.event.status).toBe('confirmed');
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it('saves an added extra', async () => {
    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 1/);
    await goTo(/EXTRAS 0/);
    fireEvent.click(screen.getByText('add extra'));
    await screen.findByText('EXTRAS 1');
    fireEvent.click(screen.getByText('fill extra'));
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    await save();

    expect(server.event.total_amount).toBe(1300);
  });

  it('sets the total to zero when every line is removed', async () => {
    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 1/);
    fireEvent.click(screen.getByText('remove'));
    await screen.findByText('PRODUCTS 0');
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    await save();

    expect(server.event.total_amount).toBe(0);
  });

  it('keeps the stored total of an event that has no lines', async () => {
    server.products = [];
    server.event = { ...server.event, requires_invoice: true, tax_amount: 800, total_amount: 5800 };

    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 0/);
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    await save();

    expect(server.event.total_amount).toBe(5800);
    expect(server.event.tax_amount).toBe(800);
    expect(vi.mocked(eventService.updateItems)).toHaveBeenCalled();
  });

  it('leaves out of the save the lists that failed to load', async () => {
    vi.mocked(eventService.getEquipment).mockRejectedValue(new Error('500'));
    vi.mocked(staffService.getByEvent).mockRejectedValue(new Error('500'));
    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 1/);
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    await save();

    const [, products, , equipment, supplies, staff] = vi.mocked(eventService.updateItems).mock.calls[0];
    expect(products).toHaveLength(1);
    expect(equipment).toBeUndefined();
    expect(supplies).toEqual([]);
    expect(staff).toBeUndefined();
  });

  it('does not save when the products failed to load', async () => {
    vi.mocked(eventService.getProducts).mockRejectedValue(new Error('500'));
    render(<EventForm />);
    await screen.findByText('GENERAL');
    await goTo(/PRODUCTS 0/);
    await goTo(/EXTRAS 0/);
    await goTo(/EQUIPMENT/);
    fireEvent.click(await screen.findByRole('button', { name: /Siguiente/i }));
    fireEvent.click(await screen.findByRole('button', { name: /Guardar Evento/i }));

    expect(await screen.findByText(/No se pudo cargar el evento completo/)).toBeInTheDocument();
    expect(server.calls).toEqual([]);
  });
});
