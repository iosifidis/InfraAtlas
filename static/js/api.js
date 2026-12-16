// Centralized Fetch API Client Wrapper

let _onUnauthorized = null;

export function setUnauthorizedHandler(fn) {
    _onUnauthorized = fn;
}

export function getBasePath() {
    const raw = (typeof window !== 'undefined' && window.__BASE_PATH__) ||
        document.querySelector('meta[name="base-path"]')?.getAttribute('content') ||
        '';
    return String(raw).replace(/\/+$/, '');
}

export function apiUrl(path) {
    if (!path) return getBasePath() || '/';
    if (/^https?:\/\//i.test(path)) return path;
    const base = getBasePath();
    const cleanPath = path.startsWith('/') ? path : '/' + path;
    if (base && (cleanPath === base || cleanPath.startsWith(base + '/'))) {
        return cleanPath;
    }
    return `${base}${cleanPath}`;
}

export async function apiFetch(url, options = {}) {
    const defaultHeaders = {
        'Content-Type': 'application/json',
    };

    if (options.body instanceof FormData || (typeof options.body === 'string' && options.headers?.['Content-Type'] === 'text/csv')) {
        delete defaultHeaders['Content-Type'];
    }

    const config = {
        ...options,
        headers: {
            ...defaultHeaders,
            ...options.headers,
        },
    };

    const resolvedUrl = apiUrl(url);
    const response = await fetch(resolvedUrl, config);
    const data = await response.json().catch(() => ({}));

    if (response.status === 401 && _onUnauthorized && !resolvedUrl.includes('/api/auth/')) {
        _onUnauthorized();
    }

    if (!response.ok) {
        const error = new Error(data.error || `HTTP error! Status: ${response.status}`);
        error.status = response.status;
        error.data = data;
        throw error;
    }

    return data;
}
