import {useState} from 'react';
import {api, ApiError} from '../api/client';
import {notesChanged} from '../events';
import {toast} from '../toast';

// Mirrors NoteDuplicateProps in internal/views/island.go.
export interface NoteDuplicateProps {
  body: string;
}

export function NoteDuplicate({body}: NoteDuplicateProps) {
  const [busy, setBusy] = useState(false);

  async function duplicate() {
    setBusy(true);
    try {
      await api.post('/api/notes', {body});
      toast({level: 'success', message: 'Note duplicated.'});
      document.body.dispatchEvent(new CustomEvent(notesChanged));
    } catch (err) {
      toast({
        level: 'error',
        message:
          err instanceof ApiError
            ? err.message
            : 'Could not duplicate the note.',
      });
    } finally {
      setBusy(false);
    }
  }

  return (
    <button
      type="button"
      className="btn btn-ghost btn-sm"
      disabled={busy}
      onClick={() => void duplicate()}
    >
      {busy && <span className="loading loading-spinner loading-xs" />}
      Duplicate
    </button>
  );
}
