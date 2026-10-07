import type { PropsWithChildren } from 'react';
import { Link } from 'react-router-dom';

export function LameBrand({ compact = false }: { compact?: boolean }) {
  return (
    <img
      className={compact ? 'brand brand--compact' : 'brand'}
      src="/brand/lame-wordmark.png"
      width="1138"
      height="396"
      alt="Lame"
    />
  );
}

export function LameLinkButton({
  to,
  children,
  secondary = false,
}: PropsWithChildren<{ to: string; secondary?: boolean }>) {
  return (
    <Link className={`button${secondary ? ' button--secondary' : ''}`} to={to}>
      {children}
    </Link>
  );
}

export function LameCard({ children }: PropsWithChildren) {
  return <section className="card stack">{children}</section>;
}

export function LameStatusChip({ children }: PropsWithChildren) {
  return <span className="status-chip">{children}</span>;
}

export function LameEmptyState({
  title,
  children,
}: PropsWithChildren<{ title: string }>) {
  return (
    <div className="empty-state stack">
      <svg
        className="outline-icon"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <path d="M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 11v6M12 7v.1" />
      </svg>
      <h2>{title}</h2>
      <p>{children}</p>
    </div>
  );
}
