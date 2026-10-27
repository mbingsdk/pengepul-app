import { useEffect, useId, useRef, type PropsWithChildren } from 'react';
import { Icon } from './Icon';

// Native modal supplies focus containment and makes the background inert.
// Closing/unmounting also restores focus and document scrolling.
export function SidePanel({
  title,
  onDismiss,
  children,
  navigation = false,
}: PropsWithChildren<{
  title: string;
  onDismiss: () => void;
  navigation?: boolean;
}>) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current!;
    const previous = document.activeElement;
    const overflow = document.body.style.overflow;
    dialog.showModal();
    document.body.style.overflow = 'hidden';
    return () => {
      dialog.close();
      document.body.style.overflow = overflow;
      if (previous instanceof HTMLElement && previous.isConnected)
        previous.focus();
    };
  }, []);
  return (
    <dialog
      ref={ref}
      className={`side-panel${navigation ? ' side-panel--navigation' : ''}`}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        onDismiss();
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget) onDismiss();
      }}
    >
      <div className="panel-layout">
        <header className="panel-header">
          <h2 id={titleId}>{title}</h2>
          <button
            className="icon-button"
            aria-label={navigation ? 'Tutup navigasi' : 'Tutup panel'}
            onClick={onDismiss}
          >
            <Icon name="close" />
          </button>
        </header>
        <div className="panel-scroll">{children}</div>
        {!navigation && (
          <footer className="panel-footer">
            <button className="button button--secondary" onClick={onDismiss}>
              Tutup detail
            </button>
          </footer>
        )}
      </div>
    </dialog>
  );
}
