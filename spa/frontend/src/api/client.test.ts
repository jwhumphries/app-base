import {beforeEach, describe, expect, it, vi} from 'vitest';
import {jsonResponse} from '../test/utils';
import {api, ApiError} from './client';

describe('api client', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('returns parsed JSON on success', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({id: 1}));
    await expect(api.get('/api/notes/1')).resolves.toEqual({id: 1});
  });

  it('returns undefined for 204 responses', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response(null, {status: 204}));
    await expect(api.delete('/api/notes/1')).resolves.toBeUndefined();
  });

  it('throws ApiError with the server message, status and body', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({message: 'body is required', field: 'body'}, 400),
    );
    const err: unknown = await api
      .post('/api/notes', {})
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const apiErr = err as ApiError;
    expect(apiErr.status).toBe(400);
    expect(apiErr.message).toBe('body is required');
    expect(apiErr.body).toEqual({message: 'body is required', field: 'body'});
  });

  it('keeps the status text when the error body is not JSON', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('upstream down', {status: 502, statusText: 'Bad Gateway'}),
    );
    await expect(api.get('/api/notes')).rejects.toMatchObject({
      status: 502,
      message: 'Bad Gateway',
    });
  });

  it('sends JSON bodies with a content type, and none without a body', async () => {
    vi.mocked(fetch).mockImplementation(() =>
      Promise.resolve(jsonResponse({})),
    );
    await api.post('/api/notes', {body: 'hi'});
    await api.get('/api/notes');

    const [, postInit] = vi.mocked(fetch).mock.calls[0]!;
    expect(postInit?.method).toBe('POST');
    expect(postInit?.body).toBe('{"body":"hi"}');
    expect(new Headers(postInit?.headers).get('Content-Type')).toBe(
      'application/json',
    );
    const [, getInit] = vi.mocked(fetch).mock.calls[1]!;
    expect(new Headers(getInit?.headers).has('Content-Type')).toBe(false);
  });
});
