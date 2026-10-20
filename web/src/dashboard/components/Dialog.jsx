import { useEffect, useRef } from 'react';
import { X } from 'lucide-react';

export default function Dialog({ title, onDismiss, children }) {
  const ref = useRef(null);
  useEffect(() => {
    const modal = ref.current;
    modal.showModal();
    modal.querySelector('textarea,input')?.focus();
    return () => modal.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-labelledby="modal-title"
      onCancel={onDismiss}
      onClick={(event) => {
        if (event.target === ref.current) onDismiss();
      }}
    >
      <div className="dialog-content">
        <header>
          <h2 id="modal-title">{title}</h2>
          <button
            className="icon-button"
            aria-label="Close"
            onClick={onDismiss}
          >
            <X />
          </button>
        </header>
        {children}
      </div>
    </dialog>
  );
}
