import type { ReactNode } from 'react';

interface SeriesPoint {
  label: string;
  value: number;
}

interface MiniChartProps {
  title: string;
  data: SeriesPoint[];
  colors?: string[];
}

export function MiniChart({
  title,
  data,
  colors = ['#2a7fae', '#b42318'],
}: MiniChartProps) {
  const max = Math.max(1, ...data.map((d) => d.value));

  return (
    <motionChartCard title={title}>
      <svg
        viewBox={`0 0 ${Math.max(data.length * 36, 120)} 120`}
        width="100%"
        height="140"
        role="img"
        aria-label={title}
      >
        {data.map((point, i) => {
          const barH = (point.value / max) * 88;
          const x = 8 + i * 36;
          const color = colors[i % colors.length];
          return (
            <g key={point.label}>
              <rect
                x={x}
                y={100 - barH}
                width={28}
                height={barH}
                rx={4}
                fill={color}
                opacity={0.85}
              />
              <text
                x={x + 14}
                y={112}
                textAnchor="middle"
                fontSize="8"
                fill="#4a6278"
              >
                {point.label.length > 6 ? `${point.label.slice(0, 5)}…` : point.label}
              </text>
            </g>
          );
        })}
      </svg>
    </motionChartCard>
  );
}

interface HourlyApproval {
  hour: string;
  approved: number;
  denied: number;
}

export function ApprovalsHourlyChart({
  title,
  data,
}: {
  title: string;
  data: HourlyApproval[];
}) {
  const max = Math.max(1, ...data.flatMap((d) => [d.approved, d.denied]));

  return (
    <motionChartCard title={title}>
      <svg
        viewBox={`0 0 ${Math.max(data.length * 40, 160)} 130`}
        width="100%"
        height="150"
        role="img"
        aria-label={title}
      >
        {data.map((row, i) => {
          const x = 10 + i * 40;
          const approvedH = (row.approved / max) * 80;
          const deniedH = (row.denied / max) * 80;
          return (
            <g key={row.hour}>
              <rect
                x={x}
                y={95 - approvedH}
                width={14}
                height={approvedH}
                rx={3}
                fill="#1a7f4b"
                opacity={0.9}
              />
              <rect
                x={x + 16}
                y={95 - deniedH}
                width={14}
                height={deniedH}
                rx={3}
                fill="#b42318"
                opacity={0.85}
              />
              <text x={x + 15} y={110} textAnchor="middle" fontSize="7" fill="#4a6278">
                {row.hour.slice(-5)}
              </text>
            </g>
          );
        })}
      </svg>
    </motionChartCard>
  );
}

function motionChartCard({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="card">
      <h3 style={{ fontSize: '0.95rem', marginBottom: '0.5rem' }}>{title}</h3>
      {children}
    </div>
  );
}