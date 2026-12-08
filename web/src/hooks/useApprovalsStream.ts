import { useEffect, useState } from 'react';
import { api } from '../api/api';

export type StreamStatus = 'connected' | 'reconnecting' | 'unsupported' | 'idle';

/**
 * Subscribes to approval SSE when the API exposes /approvals/stream.
 * Falls back to polling-only UI when EventSource is unavailable or returns 404.
 */
export function useApprovalsStream(
  onEvent: () => void,
  enabled: boolean,
): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>('idle');

  useEffect(() => {
    if (!enabled || typeof EventSource === 'undefined') {
      setStatus('unsupported');
      return;
    }

    let es: EventSource | null = null;
    let disposed = false;
    let retryMs = 2000;

    const connect = () => {
      if (disposed) return;
      setStatus('reconnecting');
      const url = api.approvals.streamUrl();
      es = new EventSource(url, { withCredentials: true });

      es.onopen = () => {
        if (!disposed) {
          setStatus('connected');
          retryMs = 2000;
        }
      };

      es.onmessage = () => {
        onEvent();
      };

      es.addEventListener('approval', () => {
        onEvent();
      });

      es.onerror = () => {
        es?.close();
        if (disposed) return;
        setStatus('reconnecting');
        window.setTimeout(connect, retryMs);
        retryMs = Math.min(retryMs * 1.5, 30000);
      };
    };

    connect();

    return () => {
      disposed = true;
      es?.close();
      setStatus('idle');
    };
  }, [enabled, onEvent]);

  return status;
}