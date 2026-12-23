import { describe, it, expect, vi, beforeEach } from 'vitest';
import { eventService } from './eventService';
import { api } from '../lib/api';

vi.mock('../lib/api', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('eventService', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('getAll calls api.get', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getAll();
    expect(api.get).toHaveBeenCalledWith('/events');
  });

  it('getPage calls api.get with pagination params and returns envelope', async () => {
    const response = { data: [{ id: '1' }], total: 1, page: 3, limit: 15, total_pages: 1 };
    (api.get as any).mockResolvedValue(response);

    await expect(eventService.getPage({ page: 3, limit: 15, sort: 'event_date', order: 'desc' })).resolves.toEqual(response);
    expect(api.get).toHaveBeenCalledWith('/events', { page: '3', limit: '15', sort: 'event_date', order: 'desc' });
  });

  it('getPage sends the local day for the upcoming sort', async () => {
    (api.get as any).mockResolvedValue({ data: [] });
    await eventService.getPage({ page: 1, limit: 10, sort: 'upcoming', today: '2026-12-22' });
    expect(api.get).toHaveBeenCalledWith('/events', { page: '1', limit: '10', sort: 'upcoming', today: '2026-12-22' });
  });

  it('getByDateRange calls api.get with params', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getByDateRange('start', 'end');
    expect(api.get).toHaveBeenCalledWith('/events', { start: 'start', end: 'end' });
  });

  it('getByClientId calls api.get with params', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getByClientId('client-1');
    expect(api.get).toHaveBeenCalledWith('/events', { client_id: 'client-1' });
  });

  it('getById calls api.get', async () => {
    (api.get as any).mockResolvedValue({ id: '1' });
    await eventService.getById('1');
    expect(api.get).toHaveBeenCalledWith('/events/1');
  });

  it('create calls api.post', async () => {
    (api.post as any).mockResolvedValue({ id: '1' });
    await eventService.create({ service_type: 'Test' } as any);
    expect(api.post).toHaveBeenCalledWith('/events', { service_type: 'Test' });
  });

  it('update calls api.put', async () => {
    (api.put as any).mockResolvedValue({ id: '1' });
    await eventService.update('1', { service_type: 'Updated' } as any);
    expect(api.put).toHaveBeenCalledWith('/events/1', { service_type: 'Updated' });
  });

  it('delete calls api.delete', async () => {
    (api.delete as any).mockResolvedValue({});
    await eventService.delete('1');
    expect(api.delete).toHaveBeenCalledWith('/events/1');
  });

  it('getUpcoming calls api.get with limit', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getUpcoming(5);
    expect(api.get).toHaveBeenCalledWith('/events/upcoming', { limit: '5' });
  });

  it('getProducts calls api.get with event id', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getProducts('event-1');
    expect(api.get).toHaveBeenCalledWith('/events/event-1/products');
  });

  it('getExtras calls api.get with event id', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getExtras('event-1');
    expect(api.get).toHaveBeenCalledWith('/events/event-1/extras');
  });

  it('updateItems maps products and extras payloads', async () => {
    (api.put as any).mockResolvedValue({});

    await eventService.updateItems(
      'event-1',
      [{ productId: 'p1', quantity: 2, unitPrice: 100, discount: 5 }],
      [{ description: 'Transporte', cost: 50, price: 80, exclude_utility: true }],
    );

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [
        {
          product_id: 'p1',
          quantity: 2,
          unit_price: 100,
          discount: 5,
        },
      ],
      extras: [
        {
          description: 'Transporte',
          cost: 50,
          price: 80,
          exclude_utility: true,
          include_in_checklist: true,
        },
      ],
    });
  });

  it('addProducts merges existing products and extras', async () => {
    (api.get as any)
      .mockResolvedValueOnce([
        { product_id: 'p1', quantity: 1, unit_price: 50, discount: 0 },
      ])
      .mockResolvedValueOnce([
        { description: 'Extra', cost: 10, price: 15, exclude_utility: false },
      ]);
    (api.put as any).mockResolvedValue({});

    await eventService.addProducts('event-1', [
      { productId: 'p2', quantity: 2, unitPrice: 80, discount: 0 },
    ]);

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [
        { product_id: 'p1', quantity: 1, unit_price: 50, discount: 0 },
        { product_id: 'p2', quantity: 2, unit_price: 80, discount: 0 },
      ],
      extras: [
        { description: 'Extra', cost: 10, price: 15, exclude_utility: false, include_in_checklist: true },
      ],
    });
  });

  it('updateProducts keeps extras', async () => {
    (api.get as any).mockResolvedValue([
      { description: 'Extra', cost: 10, price: 15, exclude_utility: false },
    ]);
    (api.put as any).mockResolvedValue({});

    await eventService.updateProducts('event-1', [
      { productId: 'p2', quantity: 2, unitPrice: 80, discount: 0 },
    ]);

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [
        { product_id: 'p2', quantity: 2, unit_price: 80, discount: 0 },
      ],
      extras: [
        { description: 'Extra', cost: 10, price: 15, exclude_utility: false, include_in_checklist: true },
      ],
    });
  });

  it('updateExtras keeps products', async () => {
    (api.get as any).mockResolvedValue([
      { product_id: 'p1', quantity: 1, unit_price: 50, discount: 0 },
    ]);
    (api.put as any).mockResolvedValue({});

    await eventService.updateExtras('event-1', [
      { description: 'Transporte', cost: 50, price: 80, exclude_utility: true },
    ]);

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [
        { product_id: 'p1', quantity: 1, unit_price: 50, discount: 0 },
      ],
      extras: [
        { description: 'Transporte', cost: 50, price: 80, exclude_utility: true, include_in_checklist: true },
      ],
    });
  });

  it('updateItems includes equipment when provided', async () => {
    (api.put as any).mockResolvedValue({});

    await eventService.updateItems(
      'event-1',
      [{ productId: 'p1', quantity: 1, unitPrice: 100 }],
      [{ description: 'Extra', cost: 10, price: 20, exclude_utility: false }],
      [{ inventoryId: 'inv-1', quantity: 3, notes: 'fragile' }],
    );

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [{ product_id: 'p1', quantity: 1, unit_price: 100, discount: 0 }],
      extras: [{ description: 'Extra', cost: 10, price: 20, exclude_utility: false, include_in_checklist: true }],
      equipment: [{ inventory_id: 'inv-1', quantity: 3, notes: 'fragile' }],
    });
  });

  // ---------------------------------------------------------------------
  // updateItems — staff payload mapping (Ola 1: shift + status)
  // ---------------------------------------------------------------------

  it('updateItems omits status from staff payload when input is null (preserve semantics)', async () => {
    (api.put as any).mockResolvedValue({});

    await eventService.updateItems(
      'event-1',
      [],
      [],
      undefined,
      undefined,
      [
        {
          staffId: 'staff-1',
          feeAmount: 200,
          shiftStart: '2026-05-01T18:00:00Z',
          shiftEnd: '2026-05-01T23:00:00Z',
          status: null,
        },
      ],
    );

    const payload = (api.put as any).mock.calls[0][1];
    const sent = payload.staff[0];
    expect(sent).not.toHaveProperty('status');
    expect(sent).toMatchObject({
      staff_id: 'staff-1',
      fee_amount: 200,
      shift_start: '2026-05-01T18:00:00Z',
      shift_end: '2026-05-01T23:00:00Z',
    });
  });

  it.each(['pending', 'confirmed', 'declined', 'cancelled'] as const)(
    'updateItems includes status verbatim when set to %s',
    async (status) => {
      (api.put as any).mockResolvedValue({});

      await eventService.updateItems(
        'event-1',
        [],
        [],
        undefined,
        undefined,
        [{ staffId: 'staff-1', status }],
      );

      const payload = (api.put as any).mock.calls[0][1];
      expect(payload.staff[0].status).toBe(status);
    },
  );

  it('updateItems sends shift_start/shift_end as null when the UI left them blank', async () => {
    (api.put as any).mockResolvedValue({});

    await eventService.updateItems(
      'event-1',
      [],
      [],
      undefined,
      undefined,
      [{ staffId: 'staff-1', feeAmount: 100 }],
    );

    const payload = (api.put as any).mock.calls[0][1];
    expect(payload.staff[0]).toMatchObject({
      staff_id: 'staff-1',
      fee_amount: 100,
      role_override: null,
      notes: null,
      shift_start: null,
      shift_end: null,
    });
    expect(payload.staff[0]).not.toHaveProperty('status');
  });

  it('updateItems back-compat: payload without staff arg matches pre-Ola1 shape', async () => {
    (api.put as any).mockResolvedValue({});

    await eventService.updateItems(
      'event-1',
      [{ productId: 'p1', quantity: 1, unitPrice: 100 }],
      [{ description: 'Extra', cost: 10, price: 20 }],
    );

    expect(api.put).toHaveBeenCalledWith('/events/event-1/items', {
      products: [{ product_id: 'p1', quantity: 1, unit_price: 100, discount: 0 }],
      extras: [{ description: 'Extra', cost: 10, price: 20, exclude_utility: false, include_in_checklist: true }],
    });
    const payload = (api.put as any).mock.calls[0][1];
    expect(payload).not.toHaveProperty('staff');
  });

  it('getEquipment calls api.get', async () => {
    (api.get as any).mockResolvedValue([]);
    await eventService.getEquipment('event-1');
    expect(api.get).toHaveBeenCalledWith('/events/event-1/equipment');
  });

  it('checkEquipmentConflicts calls api.post', async () => {
    (api.post as any).mockResolvedValue([]);
    const params = {
      event_date: '2024-01-01',
      start_time: '10:00',
      end_time: '14:00',
      inventory_ids: ['inv-1', 'inv-2'],
      exclude_event_id: 'event-1',
    };
    await eventService.checkEquipmentConflicts(params);
    expect(api.post).toHaveBeenCalledWith('/events/equipment/conflicts', params);
  });

  it('getEquipmentSuggestions calls api.post with products', async () => {
    (api.post as any).mockResolvedValue([]);
    const products = [{ product_id: 'p1', quantity: 2 }, { product_id: 'p2', quantity: 5 }];
    await eventService.getEquipmentSuggestions(products);
    expect(api.post).toHaveBeenCalledWith('/events/equipment/suggestions', { products });
  });
});
