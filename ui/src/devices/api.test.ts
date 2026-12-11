import {afterEach, describe, expect, it, vi} from 'vitest';

import {ApiError, apiUrl, del, get, message, post, put, sendStream} from '../api.js';

const answer = (status: number, body: string, statusText = '') => new Response(body, {status, statusText});

afterEach(() => vi.unstubAllGlobals());

describe("the addon's API", () => {
    it("asks by relative addresses, with the session's cookie and never from a cache", async () => {
        const fetched = vi.fn(async () => answer(200, '{"rev":3}'));
        vi.stubGlobal('fetch', fetched);
        expect(await get<{rev: number}>('api/v1/overview')).toEqual({rev: 3});
        const [url, init] = fetched.mock.calls[0] as unknown as [string, RequestInit];
        expect(url).toBe(apiUrl('api/v1/overview'));
        expect(url).toMatch(/^http.*\/api\/v1\/overview$/);
        expect(init.credentials).toBe('same-origin');
        expect(init.cache).toBe('no-store');
        expect(init.method).toBeUndefined();
    });
    it("writes with the kit's header and a JSON body", async () => {
        const fetched = vi.fn(async () => answer(200, ''));
        vi.stubGlobal('fetch', fetched);
        expect(await post('a', {level: 'full'})).toEqual({});
        await post('a');
        await put('b', {x: 1});
        await del('c');
        const calls = fetched.mock.calls as unknown as [string, RequestInit][];
        expect(calls.map((c) => c[1].method)).toEqual(['POST', 'POST', 'PUT', 'DELETE']);
        expect(calls.map((c) => c[1].body)).toEqual(['{"level":"full"}', undefined, '{"x":1}', undefined]);
        for (const c of calls) expect((c[1].headers as Record<string, string>)['X-CCU-Addon-Request']).toBe('1');
    });
    it('throws a refusal with its code, its text and its body', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn(async () => answer(409, '{"error":"not-ready","message":"not ready: x","blockers":[{"label":"x"}]}')),
        );
        const e = (await post('a').catch((x) => x)) as ApiError;
        expect(e).toBeInstanceOf(ApiError);
        expect([e.status, e.code, e.message]).toEqual([409, 'not-ready', 'not ready: x']);
        expect((e.body as {blockers: unknown[]}).blockers).toHaveLength(1);
        expect(message(e)).toBe('not ready: x');
        // an answer that is no JSON: the status says what there is to say
        vi.stubGlobal(
            'fetch',
            vi.fn(async () => answer(502, '<html>Bad Gateway</html>', 'Bad Gateway')),
        );
        const g = (await get('a').catch((x) => x)) as ApiError;
        expect([g.status, g.code, g.message, g.body]).toEqual([502, '502', 'Bad Gateway', '<html>Bad Gateway</html>']);
        expect(message('plain')).toBe('plain');
    });
    it('reads a streamed answer line by line, the progress as it comes', async () => {
        const chunks = [
            '{"progress":{"done":0,"total":2}}\n{"progr',
            'ess":{"done":1,"total":2}}\n',
            '{"result":{"ok":true}}',
        ];
        const stream = () =>
            new ReadableStream<Uint8Array>({
                start(c) {
                    for (const x of chunks) c.enqueue(new TextEncoder().encode(x));
                    c.close();
                },
            });
        const streamed = (s: ReadableStream<Uint8Array>) =>
            new Response(s, {status: 200, headers: {'Content-Type': 'application/x-ndjson'}});
        const fetched = vi.fn(async () => streamed(stream()));
        vi.stubGlobal('fetch', fetched);
        const seen: unknown[] = [];
        expect(await sendStream('PUT', 's', {x: 1}, (p) => seen.push(p))).toEqual({ok: true});
        expect(seen).toEqual([
            {done: 0, total: 2},
            {done: 1, total: 2},
        ]);
        const [, init] = fetched.mock.calls[0] as unknown as [string, RequestInit];
        expect((init.headers as Record<string, string>).Accept).toContain('application/x-ndjson');
        expect(init.body).toBe('{"x":1}');
        // a failure after the first line
        chunks.splice(0, chunks.length, '{"progress":{"done":0,"total":1}}\n{"error":"system","message":"down"}\n');
        const e = (await sendStream('PUT', 's', {}, () => {}).catch((x) => x)) as ApiError;
        expect([e.status, e.code, e.message]).toEqual([502, 'system', 'down']);
        // an error without a text, and a stream that ends before its result
        chunks.splice(0, chunks.length, '{"error":"x"}');
        expect(((await sendStream('PUT', 's', {}, () => {}).catch((x) => x)) as ApiError).message).toBe('x');
        chunks.splice(0, chunks.length, '{"progress":{"done":0,"total":1}}\n\n');
        expect(((await sendStream('PUT', 's', {}, () => {}).catch((x) => x)) as ApiError).code).toBe('stream');
        // a plain answer, and a refusal, are read as without the stream
        vi.stubGlobal(
            'fetch',
            vi.fn(async () => answer(200, '{"plain":1}')),
        );
        expect(await sendStream('PUT', 's', {}, () => {})).toEqual({plain: 1});
        vi.stubGlobal(
            'fetch',
            vi.fn(async () => answer(422, '{"error":"invalid-values","message":"m"}')),
        );
        expect(((await sendStream('PUT', 's', {}, () => {}).catch((x) => x)) as ApiError).status).toBe(422);
    });
});
