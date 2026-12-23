import { describe, it, expect, vi, afterEach } from 'vitest';
import { render, screen, fireEvent } from '@tests/customRender';
import { Modal } from './Modal';

describe('Modal', () => {
  const defaultProps = {
    isOpen: true,
    onClose: vi.fn(),
    title: 'Test Modal',
    children: <p>Modal content</p>,
  };

  afterEach(() => {
    vi.clearAllMocks();
    document.body.style.overflow = '';
  });

  it('does not render when closed', () => {
    render(<Modal {...defaultProps} isOpen={false} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('renders title and children when open', () => {
    render(<Modal {...defaultProps} />);
    expect(screen.getByText('Test Modal')).toBeInTheDocument();
    expect(screen.getByText('Modal content')).toBeInTheDocument();
  });

  it('calls onClose when close button is clicked', () => {
    const onClose = vi.fn();
    render(<Modal {...defaultProps} onClose={onClose} />);
    fireEvent.click(screen.getByLabelText('Cerrar modal'));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('calls onClose when backdrop is clicked', () => {
    const onClose = vi.fn();
    render(<Modal {...defaultProps} onClose={onClose} />);
    // The backdrop is the sibling div with aria-hidden="true" before the dialog
    const backdrop = screen.getByRole('dialog').previousElementSibling as HTMLElement;
    fireEvent.click(backdrop);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('does not call onClose when dialog content is clicked', () => {
    const onClose = vi.fn();
    render(<Modal {...defaultProps} onClose={onClose} />);
    fireEvent.click(screen.getByRole('dialog'));
    expect(onClose).not.toHaveBeenCalled();
  });

  it('calls onClose on Escape key', () => {
    const onClose = vi.fn();
    render(<Modal {...defaultProps} onClose={onClose} />);
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('does not call onClose for non-Escape keys', () => {
    const onClose = vi.fn();
    render(<Modal {...defaultProps} onClose={onClose} />);
    fireEvent.keyDown(window, { key: 'Enter' });
    fireEvent.keyDown(window, { key: 'Tab' });
    fireEvent.keyDown(window, { key: 'a' });
    expect(onClose).not.toHaveBeenCalled();
  });

  it('sets body overflow to hidden when open and restores the previous value on close', () => {
    const { rerender } = render(<Modal {...defaultProps} />);
    expect(document.body.style.overflow).toBe('hidden');

    rerender(<Modal {...defaultProps} isOpen={false} />);
    // Restores whatever overflow was present before the modal mounted (empty
    // string in this test). Previously this hard-coded `unset`, which would
    // clobber any prior scroll lock set by a parent modal or other UI.
    expect(document.body.style.overflow).toBe('');
  });

  it('preserves an existing body overflow lock when opening and closing on top of it', () => {
    document.body.style.overflow = 'hidden';
    const { rerender, unmount } = render(<Modal {...defaultProps} />);
    expect(document.body.style.overflow).toBe('hidden');

    rerender(<Modal {...defaultProps} isOpen={false} />);
    // The outer lock must survive; we should not have reset it to 'unset'.
    expect(document.body.style.overflow).toBe('hidden');

    unmount();
    document.body.style.overflow = '';
  });

  it('applies correct max-width class for each size', () => {
    const sizes = ['sm', 'md', 'lg', 'xl', '2xl'] as const;
    const expectedClasses = {
      sm: 'max-w-sm',
      md: 'max-w-md',
      lg: 'max-w-lg',
      xl: 'max-w-xl',
      '2xl': 'max-w-2xl',
    };

    for (const size of sizes) {
      const { unmount } = render(
        <Modal {...defaultProps} maxWidth={size} />
      );
      const dialog = screen.getByRole('dialog');
      expect(dialog.className).toContain(expectedClasses[size]);
      unmount();
    }
  });

  it('defaults to max-w-md when no maxWidth is specified', () => {
    render(<Modal {...defaultProps} maxWidth={undefined} />);
    const dialog = screen.getByRole('dialog');
    expect(dialog.className).toContain('max-w-md');
  });

  it('sets aria-labelledby and aria-describedby when provided', () => {
    render(
      <Modal
        {...defaultProps}
        titleId="modal-title"
        descriptionId="modal-desc"
      />
    );
    const dialog = screen.getByRole('dialog');
    expect(dialog).toHaveAttribute('aria-labelledby', 'modal-title');
    expect(dialog).toHaveAttribute('aria-describedby', 'modal-desc');
  });

  it('always sets aria-labelledby even without titleId prop', () => {
    render(<Modal {...defaultProps} />);
    const dialog = screen.getByRole('dialog');
    const labelledBy = dialog.getAttribute('aria-labelledby');
    expect(labelledBy).toBeTruthy();
    expect(document.getElementById(labelledBy!)).toHaveTextContent('Test Modal');
  });

  it('has aria-modal="true"', () => {
    render(<Modal {...defaultProps} />);
    expect(screen.getByRole('dialog')).toHaveAttribute('aria-modal', 'true');
  });

  it('renders the title with the titleId', () => {
    render(<Modal {...defaultProps} titleId="my-title" />);
    const title = screen.getByText('Test Modal');
    expect(title).toHaveAttribute('id', 'my-title');
  });

  it('marks close icon as decorative and traps Tab focus', () => {
    render(
      <Modal {...defaultProps}>
        <button type="button">First</button>
        <button type="button">Second</button>
      </Modal>,
    );
    const dialog = screen.getByRole('dialog');
    const closeBtn = screen.getByLabelText('Cerrar modal');
    expect(closeBtn.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');

    // Focus last control, Tab should wrap to first focusable inside dialog
    const second = screen.getByRole('button', { name: 'Second' });
    second.focus();
    fireEvent.keyDown(window, { key: 'Tab' });
    expect(dialog.contains(document.activeElement)).toBe(true);
  });

  it('does not re-steal focus when onClose identity changes while open', () => {
    const { rerender } = render(
      <Modal {...defaultProps} onClose={() => {}}>
        <input aria-label="reason" defaultValue="" />
      </Modal>,
    );
    const input = screen.getByLabelText('reason');
    input.focus();
    expect(document.activeElement).toBe(input);

    // Parent re-render with a new inline onClose must not refocus the dialog
    rerender(
      <Modal {...defaultProps} onClose={() => { /* new identity */ }}>
        <input aria-label="reason" defaultValue="a" />
      </Modal>,
    );
    expect(document.activeElement).toBe(screen.getByLabelText('reason'));
  });

  it('Escape closes only the topmost of two open modals', () => {
    const closeBottom = vi.fn();
    const closeTop = vi.fn();
    const both = (topOpen: boolean) => (
      <>
        <Modal {...defaultProps} onClose={closeBottom} />
        <Modal {...defaultProps} title="Top" isOpen={topOpen} onClose={closeTop} />
      </>
    );
    const { rerender } = render(both(false));
    rerender(both(true));

    fireEvent.keyDown(window, { key: 'Escape' });
    expect(closeTop).toHaveBeenCalledTimes(1);
    expect(closeBottom).not.toHaveBeenCalled();

    rerender(both(false));
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(closeBottom).toHaveBeenCalledTimes(1);
  });
});
