import { terr } from "../i18n-errors";
// Thin, typed fetch wrapper around the Nebula REST API (same origin: /api/v1).

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly field: string | undefined;
  /** Seconds the server asked us to wait (Retry-After on 429/503), if any. */
  readonly retryAfter: number | undefined;

  /** The server's own wording (English), kept for logs and support; `message` is for people. */
  readonly detail: string | undefined;

  constructor(status: number, code: string, message: string, field?: string, retryAfter?: number, detail?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.field = field;
    this.retryAfter = retryAfter;
    this.detail = detail;
  }

  get isConflict(): boolean {
    return this.status === 409;
  }
}

type TokenProvider = () => Promise<string | null>;
let tokenProvider: TokenProvider = () => Promise.resolve(null);
let onUnauthorized: () => void = () => undefined;

export function setTokenProvider(p: TokenProvider): void {
  tokenProvider = p;
}

export function setUnauthorizedHandler(h: () => void): void {
  onUnauthorized = h;
}

interface ErrorBody {
  error?: { code?: string; message?: string; field?: string };
}

export async function parseError(res: Response): Promise<ApiError> {
  let body: ErrorBody = {};
  try {
    body = (await res.json()) as ErrorBody;
  } catch {
    // non-JSON error (proxy, gateway): fall back to the status line
  }
  const code = body.error?.code ?? `http_${String(res.status)}`;
  const retryAfter = parseRetryAfter(res.headers.get("Retry-After"));
  return new ApiError(res.status, code, describeError(res.status, code, body.error?.message, retryAfter), body.error?.field, retryAfter, body.error?.message);
}

const CODES: Readonly<Record<string, string>> = terr.codes;
const STATUS: Readonly<Record<number, string>> = terr.status;
/** Codes whose server message ends in a list the person needs (": Ödədi, Portal"). */
const LISTS = new Set(["close_lock", "complete_requires"]);

/**
 * The text people see for a failed request (every screen shows err.message):
 * a translation of the server's code says what happened and what to do; a
 * code we do not know yet falls back to the status, with the server's detail
 * for input errors (only the server knows which value it refused). Server
 * errors (5xx) never show internals.
 */
export function describeError(status: number, code: string, serverMessage: string | undefined, retryAfter?: number): string {
  const detail = serverMessage?.trim() ?? "";
  let text = CODES[code];
  if (text !== undefined) {
    const cut = detail.lastIndexOf(": ");
    if (LISTS.has(code) && cut > 0 && cut + 2 < detail.length) text = terr.withDetail(text, detail.slice(cut + 2));
  } else if (status >= 500) {
    text = STATUS[status] ?? STATUS[500] ?? "";
  } else {
    const base = STATUS[status] ?? STATUS[400] ?? "";
    text = detail ? terr.withDetail(base, detail) : base;
  }
  if (retryAfter !== undefined && retryAfter > 0 && (status === 429 || status === 503)) text = `${text} ${terr.retryIn(retryAfter)}`;
  return text;
}

/** fetch, with a lost connection reported as an ApiError people can read. */
async function send(fetchImpl: typeof fetch, url: string, init: RequestInit): Promise<Response> {
  try {
    return await fetchImpl(url, init);
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") throw e;
    throw new ApiError(0, "network", terr.network, undefined, undefined, e instanceof Error ? e.message : undefined);
  }
}

/** Retry-After in delta-seconds form; the HTTP-date form is not used by our API. */
function parseRetryAfter(v: string | null): number | undefined {
  if (!v || !/^\d{1,5}$/.test(v.trim())) return undefined;
  return Number(v.trim());
}

const RATE_LIMIT_RETRIES = 3;
/** Longest Retry-After waited out silently: the per-user burst limit answers 1 s. */
const RATE_LIMIT_SHORT_WAIT_S = 2;

/**
 * Runs a request again after a short 429, waiting as long as the server
 * asked. For calls outside TanStack Query's own retry (file downloads, a
 * render before a download): a page load fires a dozen requests at once,
 * so a quick reload or two can briefly exceed the per-user burst (ADR-0004)
 * and a download would just fail. The limiter rejects before any handler
 * runs, so even a write is never applied twice. A longer wait is a
 * deliberate limit (exports, imports): that error goes to the caller,
 * which tells the person and offers a retry.
 */
export async function retryRateLimited<T>(run: () => Promise<T>): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    try {
      return await run();
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 429 || attempt >= RATE_LIMIT_RETRIES) throw err;
      const wait = err.retryAfter ?? 1;
      if (wait > RATE_LIMIT_SHORT_WAIT_S) throw err;
      await new Promise((resolve) => setTimeout(resolve, wait * 1000));
    }
  }
}

export async function api<T>(method: string, path: string, body?: unknown, fetchImpl: typeof fetch = fetch): Promise<T> {
  if (!path.startsWith("/")) throw new Error("api path must start with /");
  const headers: Record<string, string> = { Accept: "application/json" };
  const token = await tokenProvider();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== undefined) headers["Content-Type"] = "application/json";

  const res = await send(fetchImpl, "/api/v1" + path, {
    method,
    headers,
    body: body === undefined ? null : JSON.stringify(body),
    credentials: "omit", // bearer tokens only; no ambient cookies (CSRF-proof)
  });
  if (res.status === 401) {
    onUnauthorized();
  }
  if (!res.ok) throw await parseError(res);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

/** Encodes path segments so user data can never alter the URL structure. */
export function path(strings: TemplateStringsArray, ...values: (string | number)[]): string {
  return strings.reduce((acc, s, i) => acc + s + (i < values.length ? encodeURIComponent(String(values[i])) : ""), "");
}

/**
 * Posts a multipart form (file uploads). The browser sets the multipart
 * boundary; we only add the bearer token. Statuses in `bodyOn` resolve with
 * the parsed body instead of throwing (e.g. 422 import reports).
 */
export async function apiUpload(
  path: string,
  form: FormData,
  bodyOn: readonly number[] = [],
  fetchImpl: typeof fetch = fetch,
): Promise<{ status: number; body: unknown }> {
  if (!path.startsWith("/")) throw new Error("api path must start with /");
  const headers: Record<string, string> = { Accept: "application/json" };
  const token = await tokenProvider();
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await send(fetchImpl, "/api/v1" + path, { method: "POST", headers, body: form, credentials: "omit" });
  if (res.status === 401) onUnauthorized();
  if (!res.ok && !bodyOn.includes(res.status)) throw await parseError(res);
  return { status: res.status, body: (await res.json()) as unknown };
}

/**
 * Downloads a binary response (attachments) with the bearer token. Files are
 * never linked directly: there are no public or cookie-authenticated URLs.
 */
export async function apiBlob(path: string, fetchImpl: typeof fetch = fetch): Promise<Blob> {
  if (!path.startsWith("/")) throw new Error("api path must start with /");
  return retryRateLimited(async () => {
    const headers: Record<string, string> = {};
    const token = await tokenProvider();
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await send(fetchImpl, "/api/v1" + path, { headers, credentials: "omit" });
    if (res.status === 401) onUnauthorized();
    if (!res.ok) throw await parseError(res);
    return res.blob();
  });
}

/**
 * GETs a file (table exports, ADR-0040) with its Content-Disposition, so
 * the caller can keep the server's file name.
 */
export async function apiGetFile(path: string, fetchImpl: typeof fetch = fetch): Promise<{ blob: Blob; disposition: string | null }> {
  if (!path.startsWith("/")) throw new Error("api path must start with /");
  return retryRateLimited(async () => {
    const headers: Record<string, string> = {};
    const token = await tokenProvider();
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await send(fetchImpl, "/api/v1" + path, { headers, credentials: "omit" });
    if (res.status === 401) onUnauthorized();
    if (!res.ok) throw await parseError(res);
    return { blob: await res.blob(), disposition: res.headers.get("Content-Disposition") };
  });
}

/**
 * POSTs JSON and returns the binary response (evidence packages, ADR-0029)
 * with its Content-Disposition, so the caller can keep the server's file name.
 */
export async function apiPostBlob(
  path: string,
  body: unknown,
  fetchImpl: typeof fetch = fetch,
): Promise<{ blob: Blob; disposition: string | null; headers: Headers }> {
  if (!path.startsWith("/")) throw new Error("api path must start with /");
  const headers: Record<string, string> = { Accept: "application/zip, application/json", "Content-Type": "application/json" };
  const token = await tokenProvider();
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await send(fetchImpl, "/api/v1" + path, { method: "POST", headers, body: JSON.stringify(body), credentials: "omit" });
  if (res.status === 401) onUnauthorized();
  if (!res.ok) throw await parseError(res);
  return { blob: await res.blob(), disposition: res.headers.get("Content-Disposition"), headers: res.headers };
}
