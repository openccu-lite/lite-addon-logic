// The addon's API, reached by relative URLs from the page at /addons/logic/ (or wherever
// the backend serves it). A writing request carries the kit's CSRF header; the session is the
// gate's cookie, which the browser sends on its own.

export class ApiError extends Error {
    constructor(
        readonly status: number,
        readonly code: string,
        message: string,
        readonly body?: unknown,
    ) {
        super(message);
    }
}

async function parse<T>(res: Response): Promise<T> {
    const text = await res.text();
    let body: unknown = text;
    try {
        body = text ? JSON.parse(text) : {};
    } catch {
        /* not JSON */
    }
    if (!res.ok) {
        const b = body as {error?: string; message?: string};
        throw new ApiError(res.status, b?.error ?? String(res.status), b?.message ?? res.statusText, body);
    }
    return body as T;
}

export function apiUrl(path: string): string {
    return new URL(path, document.baseURI).toString();
}

export async function get<T>(path: string, signal?: AbortSignal): Promise<T> {
    const res = await fetch(apiUrl(path), {headers: {Accept: 'application/json'}, credentials: 'same-origin', cache: 'no-store', signal});
    return parse<T>(res);
}

export async function post<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
    return send<T>('POST', path, body, signal);
}

export async function put<T>(path: string, body: unknown): Promise<T> {
    return send<T>('PUT', path, body);
}

export async function patch<T>(path: string, body: unknown): Promise<T> {
    return send<T>('PATCH', path, body);
}

export async function del<T>(path: string): Promise<T> {
    return send<T>('DELETE', path, undefined);
}

export async function send<T>(method: string, path: string, body: unknown, signal?: AbortSignal): Promise<T> {
    const res = await fetch(apiUrl(path), {
        method,
        signal,
        headers: {Accept: 'application/json', 'Content-Type': 'application/json', 'X-CCU-Addon-Request': '1'},
        credentials: 'same-origin',
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    return parse<T>(res);
}


/** Sends a file as the request's body (the import's upload): the kit's header, no JSON. */
export async function upload<T>(path: string, file: Blob): Promise<T> {
    const res = await fetch(apiUrl(path), {
        method: 'POST',
        headers: {Accept: 'application/json', 'Content-Type': 'application/octet-stream', 'X-CCU-Addon-Request': '1'},
        credentials: 'same-origin',
        body: file,
    });
    return parse<T>(res);
}

const NDJSON = 'application/x-ndjson';

/**
 * A write whose answer comes as a stream of JSON lines (the settings' save): every
 * {"progress": …} goes to onProgress as it arrives, {"result": …} is the answer, {"error",
 * "message"} a failure after the first line. A server that answers plain JSON - a refusal before
 * anything was sent, or no streaming - is read as by send().
 */
export async function sendStream<T, P>(
    method: string,
    path: string,
    body: unknown,
    onProgress: (p: P) => void,
): Promise<T> {
    const res = await fetch(apiUrl(path), {
        method,
        headers: {
            Accept: `${NDJSON}, application/json`,
            'Content-Type': 'application/json',
            'X-CCU-Addon-Request': '1',
        },
        credentials: 'same-origin',
        body: JSON.stringify(body),
    });
    if (!res.ok || !res.body || !(res.headers.get('Content-Type') ?? '').startsWith(NDJSON)) return parse<T>(res);
    let result: {value: T} | undefined;
    const take = (line: string) => {
        if (!line.trim()) return;
        const o = JSON.parse(line) as {progress?: P; result?: T; error?: string; message?: string};
        if (o.progress !== undefined) onProgress(o.progress);
        else if (o.result !== undefined) result = {value: o.result};
        else if (o.error !== undefined) throw new ApiError(502, o.error, o.message ?? o.error, o);
    };
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    for (;;) {
        const {done, value} = await reader.read();
        buf += done ? decoder.decode() : decoder.decode(value, {stream: true});
        let nl: number;
        while ((nl = buf.indexOf('\n')) >= 0) {
            take(buf.slice(0, nl));
            buf = buf.slice(nl + 1);
        }
        if (done) break;
    }
    take(buf);
    if (!result) throw new ApiError(502, 'stream', 'the answer ended before the result');
    return result.value;
}

/** What went wrong, as a text. */
export const message = (e: unknown) => (e instanceof Error ? e.message : String(e));
