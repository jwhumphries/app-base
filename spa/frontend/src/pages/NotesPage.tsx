import {useRef, useState} from 'react';
import type {SubmitEvent} from 'react';
import {useCreateNote, useDeleteNote, useNotes} from '../api/notes';
import type {Note} from '../api/types';

export function NotesPage() {
  const notes = useNotes();

  return (
    <section className="space-y-6">
      <h1 className="text-2xl font-bold">Notes</h1>
      <NewNoteForm />
      {notes.isPending ? (
        <span className="loading loading-spinner" aria-label="Loading" />
      ) : notes.isError ? (
        <div role="alert" className="alert alert-error">
          <span>Could not load notes: {notes.error.message}</span>
          <button
            type="button"
            className="btn btn-sm"
            onClick={() => void notes.refetch()}
          >
            Retry
          </button>
        </div>
      ) : notes.data.length === 0 ? (
        <p className="text-base-content/70">No notes yet.</p>
      ) : (
        <NoteList notes={notes.data} />
      )}
    </section>
  );
}

function NewNoteForm() {
  const createNote = useCreateNote();
  const [body, setBody] = useState('');

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    createNote.mutate(
      {body},
      {
        onSuccess: () => {
          setBody('');
        },
      },
    );
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-2">
      <fieldset className="fieldset">
        <label htmlFor="note-body" className="fieldset-legend">
          New note
        </label>
        <textarea
          id="note-body"
          className="textarea w-full"
          required
          maxLength={1000}
          value={body}
          onChange={event => {
            setBody(event.target.value);
          }}
        />
      </fieldset>
      {createNote.isError && (
        <div role="alert" className="alert alert-error">
          {createNote.error.message}
        </div>
      )}
      <button
        type="submit"
        className="btn btn-primary"
        disabled={createNote.isPending}
      >
        Add note
      </button>
    </form>
  );
}

function NoteList({notes}: {notes: Note[]}) {
  const deleteNote = useDeleteNote();
  const [target, setTarget] = useState<Note | null>(null);
  const dialogRef = useRef<HTMLDialogElement>(null);

  function confirmDelete(note: Note) {
    setTarget(note);
    dialogRef.current?.showModal();
  }

  function handleDelete() {
    if (!target) return;
    deleteNote.mutate(target.id, {
      onSuccess: () => dialogRef.current?.close(),
    });
  }

  return (
    <>
      <ul className="list rounded-box bg-base-200">
        {notes.map(note => (
          <li key={note.id} className="list-row items-center">
            <p className="list-col-grow whitespace-pre-wrap">{note.body}</p>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              aria-label={`Delete note: ${note.body}`}
              onClick={() => {
                confirmDelete(note);
              }}
            >
              Delete
            </button>
          </li>
        ))}
      </ul>
      <dialog
        ref={dialogRef}
        className="modal"
        aria-labelledby="delete-note-title"
        onClose={() => {
          setTarget(null);
          deleteNote.reset();
        }}
      >
        <div className="modal-box">
          <h2 id="delete-note-title" className="text-lg font-bold">
            Delete this note?
          </h2>
          <p className="py-4 whitespace-pre-wrap">{target?.body}</p>
          {deleteNote.isError && (
            <div role="alert" className="alert alert-error">
              {deleteNote.error.message}
            </div>
          )}
          <div className="modal-action">
            <button
              type="button"
              className="btn"
              onClick={() => dialogRef.current?.close()}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-error"
              disabled={deleteNote.isPending}
              onClick={handleDelete}
            >
              Delete
            </button>
          </div>
        </div>
      </dialog>
    </>
  );
}
