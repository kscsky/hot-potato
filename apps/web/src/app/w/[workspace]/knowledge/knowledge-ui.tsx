"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";

export type KnowledgeIconName =
  | "search"
  | "plus"
  | "settings"
  | "arrow"
  | "back"
  | "book"
  | "check"
  | "alert"
  | "close"
  | "edit"
  | "archive"
  | "shield"
  | "refresh"
  | "trash"
  | "database";

export function KnowledgeIcon({ name }: { name: KnowledgeIconName }) {
  const paths: Record<KnowledgeIconName, ReactNode> = {
    search: (
      <>
        <circle cx="11" cy="11" r="7" />
        <path d="m20 20-3.5-3.5" />
      </>
    ),
    plus: <path d="M12 5v14M5 12h14" />,
    settings: <path d="M4 7h10M18 7h2M4 17h2M10 17h10M14 4v6M6 14v6" />,
    arrow: <path d="M5 12h14m-5-5 5 5-5 5" />,
    back: <path d="M19 12H5m5 5-5-5 5-5" />,
    book: (
      <>
        <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1-2.5-2.5Z" />
        <path d="M8 7h8M8 11h8M8 15h5" />
      </>
    ),
    check: <path d="m5 12 4 4L19 6" />,
    alert: (
      <path d="M12 8v5M12 17h.01M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" />
    ),
    close: <path d="m6 6 12 12M18 6 6 18" />,
    edit: (
      <>
        <path d="m4 16-.8 4.8L8 20l11-11-4-4L4 16Z" />
        <path d="m13.5 6.5 4 4" />
      </>
    ),
    archive: <path d="M4 8v12h16V8M3 4h18v4H3zM9 12h6" />,
    shield: (
      <>
        <path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6l-8-3Z" />
        <path d="m8.5 12 2.2 2.2 4.8-5" />
      </>
    ),
    refresh: (
      <>
        <path d="M20 7v5h-5M4 17v-5h5" />
        <path d="M6.1 8a7 7 0 0 1 11.8-1L20 12M4 12l2.1 5a7 7 0 0 0 11.8-1" />
      </>
    ),
    trash: <path d="M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6" />,
    database: (
      <>
        <ellipse cx="12" cy="5" rx="8" ry="3" />
        <path d="M4 5v7c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12v7c0 1.7 3.6 3 8 3s8-1.3 8-3v-7" />
      </>
    ),
  };
  return (
    <svg className="kb4-icon" viewBox="0 0 24 24" aria-hidden="true">
      {paths[name]}
    </svg>
  );
}

type DrawerProps = {
  title: string;
  eyebrow?: ReactNode;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
};

export function KnowledgeDrawer({
  title,
  eyebrow,
  onClose,
  children,
  footer,
}: DrawerProps) {
  const drawerRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const onCloseRef = useRef(onClose);
  const titleId = useId();

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    const previousFocus =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    closeRef.current?.focus();

    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== "Tab") return;
      const focusable = drawerRef.current?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (!focusable?.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", onKeyDown);
      if (previousFocus?.isConnected) previousFocus.focus();
    };
  }, []);

  if (typeof document === "undefined") return null;
  return createPortal(
    <div className="kb4-panel-root">
      <button
        className="kb4-panel-backdrop"
        type="button"
        aria-label="关闭抽屉"
        onClick={onClose}
      />
      <aside
        ref={drawerRef}
        className="kb4-drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
      >
        <div className="kb4-drawer-head">
          <div>
            {eyebrow}
            <h2 id={titleId}>{title}</h2>
          </div>
          <button
            ref={closeRef}
            className="kb4-close"
            type="button"
            aria-label="关闭"
            onClick={onClose}
          >
            <KnowledgeIcon name="close" />
          </button>
        </div>
        <div className="kb4-drawer-body">{children}</div>
        {footer ? <div className="kb4-drawer-foot">{footer}</div> : null}
      </aside>
    </div>,
    document.body,
  );
}
