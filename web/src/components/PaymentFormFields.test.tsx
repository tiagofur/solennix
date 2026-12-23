import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, waitFor } from "@tests/customRender";
import { PaymentFormFields } from "./PaymentFormFields";

describe("PaymentFormFields", () => {
  it("pre-fills amount with initialAmount", () => {
    render(<PaymentFormFields balance={1000} initialAmount={123.45} onSubmit={vi.fn()} />);
    const amountInput = screen.getByLabelText(/Monto/i) as HTMLInputElement;
    expect(amountInput.value).toBe("123.45");
  });

  it("defaults to the local day, not the UTC day", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    // Local evening: in zones west of UTC the UTC day is already the 22nd.
    vi.setSystemTime(new Date(2026, 11, 21, 23, 30));
    try {
      const { container } = render(<PaymentFormFields balance={1000} onSubmit={vi.fn()} />);
      expect(container.querySelector<HTMLInputElement>('input[type="date"]')?.value).toBe("2026-12-21");
    } finally {
      vi.useRealTimers();
    }
  });

  it("submits with the entered values", async () => {
    const onSubmit = vi.fn();
    render(<PaymentFormFields balance={1000} initialAmount={50} onSubmit={onSubmit} />);

    fireEvent.change(screen.getByLabelText(/Nota/i), { target: { value: "Anticipo X" } });
    fireEvent.change(screen.getByLabelText(/Método/i), { target: { value: "transfer" } });
    fireEvent.click(screen.getByRole("button", { name: /Confirmar Pago/i }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    const arg = onSubmit.mock.calls[0][0];
    expect(arg.amount).toBe(50);
    expect(arg.payment_method).toBe("transfer");
    expect(arg.notes).toBe("Anticipo X");
    expect(arg.payment_date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });

  it("shows the Saldo button when saldoAmount > 0 and fills the amount on click", async () => {
    render(<PaymentFormFields balance={1000} initialAmount={0} saldoAmount={250} onSubmit={vi.fn()} />);
    const saldoBtn = screen.getByRole("button", { name: /Saldo/i });
    fireEvent.click(saldoBtn);
    const amountInput = screen.getByLabelText(/Monto/i) as HTMLInputElement;
    await waitFor(() => expect(amountInput.value).toBe("250"));
  });

  it("hides the Saldo button when saldoAmount is undefined or zero", () => {
    const { rerender } = render(<PaymentFormFields balance={1000} initialAmount={0} onSubmit={vi.fn()} />);
    expect(screen.queryByRole("button", { name: /Saldo/i })).not.toBeInTheDocument();
    rerender(<PaymentFormFields balance={1000} initialAmount={0} saldoAmount={0} onSubmit={vi.fn()} />);
    expect(screen.queryByRole("button", { name: /Saldo/i })).not.toBeInTheDocument();
  });

  it("does not submit when amount is below the min and shows validation error", async () => {
    const onSubmit = vi.fn();
    render(<PaymentFormFields balance={1000} initialAmount={0} onSubmit={onSubmit} />);
    fireEvent.click(screen.getByRole("button", { name: /Confirmar Pago/i }));
    await waitFor(() => expect(onSubmit).not.toHaveBeenCalled());
    expect(onSubmit).not.toHaveBeenCalled();
    expect(await screen.findByText(/monto debe ser mayor a 0/i)).toBeInTheDocument();
  });

  it("uses custom submitLabel and triggers onCancel", () => {
    const onCancel = vi.fn();
    render(
      <PaymentFormFields
        balance={1000}
        initialAmount={100}
        submitLabel="Pagar y completar"
        onSubmit={vi.fn()}
        onCancel={onCancel}
      />,
    );
    expect(screen.getByRole("button", { name: /Pagar y completar/i })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Cancelar/i }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it("disables both buttons while submitting", () => {
    render(
      <PaymentFormFields
        balance={1000}
        initialAmount={100}
        isSubmitting
        onSubmit={vi.fn()}
        onCancel={vi.fn()}
      />,
    );
    expect(screen.getByRole("button", { name: /Guardando/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Cancelar/i })).toBeDisabled();
  });

  it("re-syncs amount when initialAmount prop changes", async () => {
    const { rerender } = render(<PaymentFormFields balance={1000} initialAmount={100} onSubmit={vi.fn()} />);
    const amountInput = screen.getByLabelText(/Monto/i) as HTMLInputElement;
    expect(amountInput.value).toBe("100");
    rerender(<PaymentFormFields balance={1000} initialAmount={550} onSubmit={vi.fn()} />);
    await waitFor(() => expect(amountInput.value).toBe("550"));
  });

  describe("overpayment warning", () => {
    const save = (balance: number, amount: string) => {
      const onSubmit = vi.fn();
      render(<PaymentFormFields balance={balance} currency="MXN" onSubmit={onSubmit} />);
      fireEvent.change(screen.getByLabelText(/Monto/i), { target: { value: amount } });
      fireEvent.click(screen.getByRole("button", { name: "Confirmar Pago" }));
      return onSubmit;
    };

    it("asks before saving a payment larger than the balance, then saves it on confirm", async () => {
      const onSubmit = save(1000, "1250.5");

      const dialog = await screen.findByRole("dialog", { name: "El pago supera el saldo" });
      expect(dialog).toHaveTextContent("El saldo pendiente es de $1,000.00. Este pago lo supera por $250.50.");
      expect(onSubmit).not.toHaveBeenCalled();

      fireEvent.click(screen.getByRole("button", { name: "Guardar de todos modos" }));
      expect(onSubmit).toHaveBeenCalledTimes(1);
      expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ amount: 1250.5 }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("keeps the form and saves nothing when the user corrects the amount", async () => {
      const onSubmit = save(1000, "1250");

      fireEvent.click(await screen.findByRole("button", { name: "Corregir monto" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(screen.getByLabelText(/Monto/i)).toHaveValue(1250);
      expect(onSubmit).not.toHaveBeenCalled();
    });

    it("does not warn when the payment settles the exact balance", async () => {
      // 1000.1 - 700 leaves float residue below the cent.
      const onSubmit = save(1000.1 - 700, "300.10");

      await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("treats an overpaid event as having no balance", async () => {
      save(-50, "10");

      const dialog = await screen.findByRole("dialog");
      expect(dialog).toHaveTextContent("El saldo pendiente es de $0.00. Este pago lo supera por $10.00.");
    });
  });
});
