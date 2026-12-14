// Mirrors the JSON of the Go types in internal/model.

export interface Note {
  id: number;
  body: string;
  createdAt: string;
}

export interface CreateNoteRequest {
  body: string;
}
