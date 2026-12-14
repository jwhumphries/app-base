import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import {api} from './client';
import type {ApiError} from './client';
import type {CreateNoteRequest, Note} from './types';

export const noteKeys = {
  all: ['notes'] as const,
};

export function useNotes() {
  return useQuery<Note[], ApiError>({
    queryKey: noteKeys.all,
    queryFn: () => api.get<Note[]>('/api/notes'),
  });
}

export function useCreateNote() {
  const queryClient = useQueryClient();
  return useMutation<Note, ApiError, CreateNoteRequest>({
    mutationFn: req => api.post<Note>('/api/notes', req),
    onSuccess: () => queryClient.invalidateQueries({queryKey: noteKeys.all}),
  });
}

export function useDeleteNote() {
  const queryClient = useQueryClient();
  return useMutation<undefined, ApiError, number>({
    mutationFn: id => api.delete<undefined>(`/api/notes/${id}`),
    onSuccess: () => queryClient.invalidateQueries({queryKey: noteKeys.all}),
  });
}
