interface ErrorBannerProps {
  message: string | null;
  onDismiss?: () => void;
}

export function ErrorBanner({ message, onDismiss }: ErrorBannerProps) {
  if (!message) return null;
  return (
    <div className="alert alert-error" role="alert">
      {message}
      {onDismiss ? (
        <button
          type="button"
          className="btn btn-sm btn-secondary"
          style={{ marginLeft: '0.75rem' }}
          onClick={onDismiss}
        >
          ×
        </button>
      ) : null}
    </div>
  );
}