interface StatusBadgeProps {
  status: string;
}

function badgeClass(status: string): string {
  const s = status.toLowerCase();
  if (['pending', 'expired'].includes(s)) return 'badge-pending';
  if (['approved', 'active'].includes(s)) return 'badge-approved';
  if (['denied', 'blocked', 'rejected', 'revoked', 'cancelled'].includes(s))
    return 'badge-denied';
  return 'badge-offline';
}

export function StatusBadge({ status }: StatusBadgeProps) {
  return <span className={`badge ${badgeClass(status)}`}>{status}</span>;
}