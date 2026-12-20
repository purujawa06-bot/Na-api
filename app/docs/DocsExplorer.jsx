'use client';

import React, { useEffect, useMemo, useRef, useState } from 'react';

const BACKEND_URL = 'https://na-api-nue-api-e7bfd3f4.koyeb.app';
const HEALTH_URL = BACKEND_URL + '/healthz';

const CARD_CLASS = 'docs-card rounded-2xl';

// Genre = tool category. Add new tools under the matching genre;
// the server mounts /mcp/<genre> automatically from its registry.
const genres = [
    {
        id: 'meta',
        name: 'Meta',
        icon: 'server',
        endpoint: '/mcp',
        description: 'Gateway endpoint with 3 meta-tools to list, search, and execute all PuruTools MCP tools.',
        tools: [
            {
                name: 'tools_list',
                icon: 'list',
                description: 'List all available PuruTools MCP tools across all genres. Returns tool name, genre, endpoint, description, and input schema.',
                parameters: [
                    { name: 'genre', type: 'string', required: false, description: 'Optional genre filter, for example web or speechma.' },
                ],
                example: {
                    genre: 'web',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'total', type: 'integer', description: 'Number of tools returned.' },
                        { name: 'tools', type: 'array', description: 'Tool entries with name, genre, endpoint, description, and input_schema.' },
                    ],
                },
            },
            {
                name: 'tools_search',
                icon: 'search',
                description: 'Search available PuruTools MCP tools by keyword. Matches tool name, description, and genre. Returns matching tools with their input schemas.',
                parameters: [
                    { name: 'query', type: 'string', required: false, description: 'Search text matched against tool name, description, and genre.' },
                    { name: 'genre', type: 'string', required: false, description: 'Optional genre filter, for example web or speechma.' },
                    { name: 'limit', type: 'integer', required: false, description: 'Maximum number of results to return. Default: 20.' },
                ],
                example: {
                    query: 'speech',
                    limit: 10,
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'total', type: 'integer', description: 'Number of matching tools returned.' },
                        { name: 'tools', type: 'array', description: 'Matching tool entries with name, genre, endpoint, description, and input_schema.' },
                    ],
                },
            },
            {
                name: 'tools_execute',
                icon: 'send',
                description: 'Execute any PuruTools MCP tool by name. Use tools_list or tools_search first to discover tool names and input schemas.',
                parameters: [
                    { name: 'name', type: 'string', required: true, description: 'Tool name to execute (from tools_list or tools_search).' },
                    { name: 'arguments', type: 'object', required: false, description: 'Arguments object for the tool, matching its input schema.' },
                ],
                example: {
                    name: 'web_fetch',
                    arguments: {
                        url: 'https://example.com',
                        response_type: 'text',
                    },
                },
                response: {
                    kind: 'Proxied tool result',
                    fields: [
                        { name: '(proxied)', type: 'any', description: 'Returns the executed tool result as-is (same content/structured output as calling the tool directly).' },
                    ],
                },
            },
        ],
    },
    {
        id: 'web',
        name: 'Web',
        icon: 'globe',
        endpoint: '/mcp/web',
        description: 'Fetch and read content from the public web and send custom HTTP requests.',
        tools: [
            {
                name: 'web_fetch',
                icon: 'download',
                description: 'Fetch content from a URL. Returns paged content as text or raw HTML. Use http_request for custom methods, headers, and body.',
                parameters: [
                    { name: 'url', type: 'string', required: true, description: 'The HTTP or HTTPS URL to fetch.' },
                    { name: 'start_line', type: 'integer', required: false, description: '1-based line number to start reading from. Default: 1.' },
                    { name: 'length', type: 'integer', required: false, description: 'Maximum number of lines to return. Default: 200. Max: 2000.' },
                    { name: 'response_type', type: 'string', required: false, description: 'Response format: text or html. Default: text.' },
                ],
                example: {
                    url: 'https://example.com',
                    start_line: 1,
                    length: 50,
                    response_type: 'text',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'url', type: 'string', description: 'The fetched URL.' },
                        { name: 'response_type', type: 'string', description: 'Format used: text or html.' },
                        { name: 'content_type', type: 'string', description: 'Content-Type header of the origin response.' },
                        { name: 'start_line', type: 'integer', description: 'First line returned (1-based).' },
                        { name: 'end_line', type: 'integer', description: 'Last line returned (1-based, inclusive).' },
                        { name: 'total_lines', type: 'integer', description: 'Total lines available before paging.' },
                        { name: 'truncated', type: 'boolean', description: 'True if more lines or bytes remain beyond this page.' },
                        { name: 'content', type: 'string', description: 'The paged content in the requested format.' },
                    ],
                },
            },
            {
                name: 'http_request',
                icon: 'send',
                description: 'Send a custom HTTP request with any method, headers, and body set by the caller. Returns status, headers, and body even for 4xx/5xx responses. Use web_fetch for simple paged GET.',
                parameters: [
                    { name: 'url', type: 'string', required: true, description: 'The HTTP or HTTPS URL to request.' },
                    { name: 'method', type: 'string', required: false, description: 'HTTP method: GET, POST, PUT, PATCH, DELETE, HEAD, or OPTIONS. Default: GET.' },
                    { name: 'headers', type: 'object', required: false, description: 'Request headers to set, as a JSON object of name/value strings. Default: none.' },
                    { name: 'body', type: 'string', required: false, description: 'Raw request body to send, for example JSON text. Default: empty.' },
                ],
                example: {
                    url: 'https://example.com/api/items',
                    method: 'POST',
                    headers: {
                        'Content-Type': 'application/json',
                        Authorization: 'Bearer YOUR_TOKEN',
                    },
                    body: '{"name":"example"}',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'url', type: 'string', description: 'The final URL after redirects.' },
                        { name: 'method', type: 'string', description: 'The method that was sent.' },
                        { name: 'status', type: 'integer', description: 'HTTP status code of the response.' },
                        { name: 'ok', type: 'boolean', description: 'True for 2xx responses.' },
                        { name: 'headers', type: 'object', description: 'Response headers as name/value strings.' },
                        { name: 'body', type: 'string', description: 'Response body as text. Max 1 MiB.' },
                        { name: 'truncated', type: 'boolean', description: 'True if the response body exceeded 1 MiB and was cut.' },
                    ],
                },
            },
        ],
    },
    {
        id: 'speechma',
        name: 'SpeechMa',
        icon: 'audio',
        endpoint: '/mcp/speechma',
        description: 'Captcha-gated text-to-speech: solve a captcha, then generate speech audio.',
        tools: [
            {
                name: 'speechma_captcha',
                icon: 'image',
                description: 'Get a SpeechMa captcha challenge, store its image as self-hosted temp media, and return the public download URL plus token, expiry, and cookie. Show the image at download_url to the user, then pass the entered code with the token and cookie to speechma_tts. The file is temporary and auto-deleted after 10 minutes.',
                parameters: [
                    { name: 'cookie', type: 'string', required: false, description: 'Optional Cookie header to send, for example the cookie from a previous speechma_captcha call. Default: none.' },
                ],
                example: {
                    cookie: 'smgeo=...',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'download_url', type: 'string', description: 'Public download URL of the captcha image (self-hosted at /public/temp/..., auto-deleted after 10 minutes). Tokens expire after about 10 minutes.' },
                        { name: 'token', type: 'string', description: 'Captcha token to pass to speechma_tts.' },
                        { name: 'expires', type: 'integer', description: 'Token expiry as unix seconds.' },
                        { name: 'cookie', type: 'string', description: 'Session cookie to pass back to speechma_tts (may be empty).' },
                    ],
                },
            },
            {
                name: 'speechma_tts',
                icon: 'audio',
                description: 'Verify a SpeechMa captcha code and generate speech audio (MP3) for text in a chosen voice, stored as self-hosted temp media. Returns the public download URL as structured output when generation finishes synchronously. Use speechma_captcha first to get the token and cookie. Long or busy generations are async: then this returns job_id with job_status processing and no download_url yet — call speechma_poll with that job_id repeatedly (waiting retry_after_seconds between calls) until it returns download_url. The final file is temporary and auto-deleted after 10 minutes.',
                parameters: [
                    { name: 'text', type: 'string', required: true, description: 'The text to read aloud.' },
                    { name: 'voice', type: 'string', required: false, description: 'SpeechMa voice id. Default: ai-id-id-documentary-m.' },
                    { name: 'captcha_code', type: 'string', required: true, description: 'The code shown in the speechma_captcha image.' },
                    { name: 'captcha_token', type: 'string', required: true, description: 'The token returned by speechma_captcha.' },
                    { name: 'cookie', type: 'string', required: false, description: 'Cookie header returned by speechma_captcha. Default: none.' },
                ],
                example: {
                    text: 'Halo dunia',
                    voice: 'ai-id-id-documentary-m',
                    captcha_code: '12345',
                    captcha_token: 'TOKEN_FROM_SPEECHMA_CAPTCHA',
                    cookie: 'smgeo=...',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'download_url', type: 'string', description: 'Public download URL of the generated MP3 (self-hosted at /public/temp/..., auto-deleted after 10 minutes). Empty while job_status is processing.' },
                        { name: 'job_id', type: 'string', description: 'Async job id to pass to speechma_poll when generation did not finish synchronously.' },
                        { name: 'job_status', type: 'string', description: 'Job state: done (audio ready), processing, or queued.' },
                        { name: 'retry_after_seconds', type: 'integer', description: 'Seconds to wait before the next speechma_poll call (processing jobs only).' },
                        { name: 'manual_poll_url', type: 'string', description: 'Manual GET endpoint URL for polling this job via curl (English JSON response) when job_status is processing.' },
                        { name: 'message', type: 'string', description: 'Human-readable English status message with manual polling instructions when job_status is processing.' },
                        { name: 'voice', type: 'string', description: 'The voice id that was used.' },
                        { name: 'mime_type', type: 'string', description: 'Audio content type, for example audio/mpeg.' },
                        { name: 'size_bytes', type: 'integer', description: 'Generated audio size in bytes. Max 10 MiB.' },
                        { name: 'status', type: 'integer', description: 'HTTP status of the TTS request.' },
                    ],
                },
            },
            {
                name: 'speechma_poll',
                icon: 'audio',
                description: 'Poll an async SpeechMa TTS job by job_id (from speechma_tts). Call repeatedly, waiting retry_after_seconds between calls, until job_status is done and download_url is present. While the job is still queued or processing it returns the same job_id with job_status and retry_after_seconds. Manual polling is also available via HTTP GET (English JSON, one poll per request): GET /api/speechma/poll?job_id=<JOB_ID>. The finished MP3 is stored as self-hosted temp media and auto-deleted after 10 minutes.',
                parameters: [
                    { name: 'job_id', type: 'string', required: false, description: 'The job_id returned by speechma_tts when job_status is processing.' },
                    { name: 'job_token', type: 'string', required: false, description: 'Alias for job_id (the upstream job_token).' },
                    { name: 'cookie', type: 'string', required: false, description: 'Cookie header returned by speechma_tts. Default: none.' },
                ],
                example: {
                    job_id: 'JOB_ID_FROM_SPEECHMA_TTS',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'download_url', type: 'string', description: 'Public download URL of the finished MP3 (self-hosted at /public/temp/..., auto-deleted after 10 minutes) when job_status is done.' },
                        { name: 'job_id', type: 'string', description: 'The job id to poll again while the job is not done.' },
                        { name: 'job_status', type: 'string', description: 'Job state: done (audio ready), processing, or queued.' },
                        { name: 'retry_after_seconds', type: 'integer', description: 'Seconds to wait before the next speechma_poll call.' },
                        { name: 'manual_poll_url', type: 'string', description: 'Manual GET endpoint URL for polling this job via curl (English JSON response).' },
                        { name: 'message', type: 'string', description: 'Human-readable English status message with manual polling instructions.' },
                        { name: 'mime_type', type: 'string', description: 'Audio content type, for example audio/mpeg.' },
                        { name: 'size_bytes', type: 'integer', description: 'Generated audio size in bytes. Max 10 MiB.' },
                        { name: 'status', type: 'integer', description: 'HTTP status of the poll request.' },
                    ],
                },
            },
            {
                name: 'speechma_voices',
                icon: 'list',
                description: 'List voices from the SpeechMa catalogs (studio, hd, api, or all merged: 2,300+ voices), with optional language, gender, and search filters plus paging. Dub voices are for dubbing only.',
                parameters: [
                    { name: 'source', type: 'string', required: false, description: 'Catalog to list: all (default), studio, hd, api, or dub.' },
                    { name: 'language', type: 'string', required: false, description: 'Only voices whose language contains this text, case-insensitive. Default: all languages.' },
                    { name: 'gender', type: 'string', required: false, description: 'Only voices with this gender (Male or Female), case-insensitive. Default: all.' },
                    { name: 'query', type: 'string', required: false, description: 'Search text matched against voice id, name, alias, language, country, and style. Default: none.' },
                    { name: 'limit', type: 'integer', required: false, description: 'Maximum number of voices to return; 0 returns all matches. Default: 0.' },
                    { name: 'offset', type: 'integer', required: false, description: 'Number of matching voices to skip before returning. Default: 0.' },
                ],
                example: {
                    source: 'all',
                    language: 'Indonesian',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'total', type: 'integer', description: 'Total voices matching the filters, before paging.' },
                        { name: 'count', type: 'integer', description: 'Number of voices returned in this page.' },
                        { name: 'offset', type: 'integer', description: 'Offset that was applied.' },
                        { name: 'limit', type: 'integer', description: 'Limit that was applied (0 = all matches).' },
                        { name: 'counts', type: 'object', description: 'Catalog sizes found: studio, hd, api (and dub when requested).' },
                        { name: 'voices', type: 'object[]', description: 'Voice objects: id, name, source, gender, language, country, alias, plus preview_url / styles / tier when available.' },
                    ],
                },
            },
        ],
    },
    {
        id: 'describeimage',
        name: 'DescribeImage',
        icon: 'image',
        endpoint: '/mcp/describeimage',
        description: 'Ask questions about an image with DescribeImage.ai vision chat (Gemini).',
        tools: [
            {
                name: 'describeimage_ask_with_image',
                icon: 'image',
                description: 'Ask a question about an image using DescribeImage.ai chat-with-image (Gemini vision). Provide an image via image_url or image_base64 plus a prompt; optionally pass previous messages for follow-up questions. Returns the AI answer as text. No login or captcha is required for the free tier.',
                parameters: [
                    { name: 'prompt', type: 'string', required: true, description: "The question or instruction to ask about the image, for example 'Describe this image in detail' or 'What text is visible in this image?'" },
                    { name: 'image_url', type: 'string', required: false, description: 'Public http(s) URL of the image to ask about. Either image_url or image_base64 is required. The server downloads the image (max 20 MiB) and forwards it to DescribeImage.ai.' },
                    { name: 'image_base64', type: 'string', required: false, description: 'The image as a base64 data URL (data:image/jpeg;base64,...) or raw base64 string. JPEG, PNG, GIF, WebP, BMP, AVIF, and HEIC are supported, max 20 MiB. Either image_url or image_base64 is required.' },
                    { name: 'image_content_type', type: 'string', required: false, description: 'MIME type of a raw base64 image without a data URL prefix, for example image/jpeg. Detected automatically from the image bytes when possible.' },
                    { name: 'language', type: 'string', required: false, description: 'Answer language code, for example en, id, es, de, ja. Default: en.' },
                    { name: 'messages', type: 'object[]', required: false, description: 'Previous conversation history for follow-up questions, oldest first. Each entry has a role (user or assistant) and content.' },
                ],
                example: {
                    prompt: 'Describe this image in detail, in Indonesian.',
                    image_url: 'https://example.com/photo.jpg',
                    language: 'id',
                },
                response: {
                    kind: 'Structured output (JSON)',
                    fields: [
                        { name: 'answer', type: 'string', description: 'The AI answer about the image.' },
                        { name: 'prompt', type: 'string', description: 'The prompt that was sent.' },
                        { name: 'language', type: 'string', description: 'Answer language used.' },
                        { name: 'image_kind', type: 'string', description: 'How the image was sent upstream: data_url or r2_url.' },
                        { name: 'model', type: 'string', description: 'Upstream model reported by DescribeImage.ai, when available.' },
                        { name: 'usage', type: 'object', description: 'Token usage (prompt_tokens, completion_tokens, total_tokens) when reported.' },
                    ],
                },
            },
        ],
    },
];

const totalTools = genres.reduce((sum, genre) => sum + genre.tools.length, 0);

const TOOL_TABS = [
    { id: 'params', label: 'Params' },
    { id: 'example', label: 'Example' },
    { id: 'response', label: 'Response' },
];

const ICONS = {
    server: (
        <>
            <rect x="2.5" y="3.5" width="19" height="7" rx="2" />
            <rect x="2.5" y="13.5" width="19" height="7" rx="2" />
            <path d="M6.5 7h.01M6.5 17h.01" />
        </>
    ),
    globe: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M3 12h18" />
            <path d="M12 3a15 15 0 0 1 0 18" />
            <path d="M12 3a15 15 0 0 0 0 18" />
        </>
    ),
    download: (
        <>
            <path d="M12 3v12" />
            <path d="m8 11 4 4 4-4" />
            <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
        </>
    ),
    fileDown: (
        <>
            <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
            <path d="M14 2v6h6" />
            <path d="M12 18v-6" />
            <path d="m9 15 3 3 3-3" />
        </>
    ),
    link: (
        <>
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
        </>
    ),
    code: (
        <>
            <path d="m16 18 6-6-6-6" />
            <path d="M8 6l-6 6 6 6" />
        </>
    ),
    info: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M12 11v5" />
            <path d="M12 8h.01" />
        </>
    ),
    search: (
        <>
            <circle cx="11" cy="11" r="7" />
            <path d="m21 21-4.3-4.3" />
        </>
    ),
    x: (
        <>
            <path d="M18 6 6 18" />
            <path d="m6 6 12 12" />
        </>
    ),
    chevronDown: <path d="m6 9 6 6 6-6" />,
    copy: (
        <>
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M5 15V5a2 2 0 0 1 2-2h10" />
        </>
    ),
    check: <path d="m5 12 5 5L20 7" />,
    external: (
        <>
            <path d="M15 3h6v6" />
            <path d="M10 14 21 3" />
            <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
        </>
    ),
    rotate: (
        <>
            <path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
            <path d="M3 3v5h5" />
        </>
    ),
    send: (
        <>
            <path d="m22 2-7 20-4-9-9-13Z" />
            <path d="M22 2 11 13" />
        </>
    ),
    audio: (
        <>
            <path d="M11 5 6 9H2v6h4l5 4V5Z" />
            <path d="M15.5 8.5a5 5 0 0 1 0 7" />
            <path d="M18.6 5.4a9 9 0 0 1 0 13.2" />
        </>
    ),
    image: (
        <>
            <rect x="3" y="3" width="18" height="18" rx="2" />
            <circle cx="9" cy="9" r="2" />
            <path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21" />
        </>
    ),
    list: (
        <>
            <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />
        </>
    ),
};

function Icon({ name, className = 'h-4 w-4' }) {
    return (
        <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.7"
            strokeLinecap="round"
            strokeLinejoin="round"
            className={className}
            aria-hidden="true"
        >
            {ICONS[name]}
        </svg>
    );
}

function pad2(n) {
    return String(n).padStart(2, '0');
}

function countLabel(n, word) {
    return n + ' ' + word + (n === 1 ? '' : 's');
}

function matches(tool, genre, query) {
    if (!query) return true;
    const haystack = [
        tool.name,
        tool.description,
        genre.name,
        genre.id,
        ...tool.parameters.map((p) => p.name),
        ...tool.response.fields.map((f) => f.name),
    ].join(' ').toLowerCase();
    return haystack.includes(query);
}

function Chevron({ open }) {
    return (
        <span
            className={
                'grid h-8 w-8 shrink-0 place-items-center rounded-full transition-colors ' +
                (open ? 'docs-chip' : 'docs-inner docs-muted')
            }
        >
            <Icon
                name="chevronDown"
                className={'h-3.5 w-3.5 ' + (open ? 'rotate-180' : '')}
            />
        </span>
    );
}

function CopyButton({ value, compact = false }) {
    const [copied, setCopied] = useState(false);

    useEffect(() => {
        if (!copied) return undefined;
        const timer = setTimeout(() => setCopied(false), 1600);
        return () => clearTimeout(timer);
    }, [copied]);

    const handleCopy = async (event) => {
        event.stopPropagation();
        try {
            await navigator.clipboard.writeText(value);
            setCopied(true);
        } catch {
            setCopied(false);
        }
    };

    return (
        <button
            type="button"
            onClick={handleCopy}
            aria-label={copied ? 'Copied' : 'Copy to clipboard'}
            className={
                compact
                    ? 'docs-action grid h-9 w-9 shrink-0 place-items-center rounded-lg active:scale-95'
                    : 'docs-action inline-flex min-h-[30px] items-center gap-1.5 rounded-md px-2 text-[11px] font-semibold active:scale-95'
            }
        >
            <Icon name={copied ? 'check' : 'copy'} className={'h-3.5 w-3.5 ' + (copied ? 'docs-accent' : '')} />
            {compact ? null : <span>{copied ? 'Copied' : 'Copy'}</span>}
        </button>
    );
}

function Disclosure({ id, icon, title, meta, open, onToggle, children }) {
    return (
        <div>
            <button
                type="button"
                onClick={onToggle}
                aria-expanded={open}
                aria-controls={id}
                className="flex min-h-[60px] w-full items-center gap-3 px-4 py-3 text-left transition-colors active:bg-[rgba(236,72,153,0.06)]"
            >
                <span className="docs-inner docs-muted grid h-10 w-10 shrink-0 place-items-center rounded-xl">
                    <Icon name={icon} className="h-[18px] w-[18px]" />
                </span>
                <span className="min-w-0 flex-1">
                    <span className="docs-ink block text-sm font-semibold">{title}</span>
                    {meta ? <span className="docs-muted mt-0.5 block truncate text-[11.5px]">{meta}</span> : null}
                </span>
                <Chevron open={open} />
            </button>
            <div id={id} aria-hidden={!open} className={'docs-collapse' + (open ? ' docs-collapse-open' : '')}>
                <div className="docs-collapse-inner">
                    <div className="px-4 pb-4">{children}</div>
                </div>
            </div>
        </div>
    );
}

function PanelMeta({ left, right }) {
    return (
        <div className="mb-2.5 flex items-center justify-between gap-2 px-0.5">
            <span className="docs-muted text-[11px] font-medium">{left}</span>
            {right ? <span className="docs-subtle shrink-0 text-[11px]">{right}</span> : null}
        </div>
    );
}

function FieldList({ fields }) {
    return (
        <ul className="docs-inner docs-stack overflow-hidden rounded-xl">
            {fields.map((field, index) => (
                <li key={field.name + '-' + index} className="px-4 py-3">
                    <div className="flex items-start justify-between gap-3">
                        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                            <code className="docs-ink break-all font-mono text-[13px] font-medium">{field.name}</code>
                            {field.required === true ? (
                                <span className="docs-chip rounded-full px-1.5 py-0.5 text-[9px] font-bold">
                                    required
                                </span>
                            ) : null}
                        </div>
                        <span className="docs-inner docs-muted shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10px]">
                            {field.type}
                        </span>
                    </div>
                    <p className="docs-body mt-1.5 text-[12.5px] leading-relaxed">{field.description}</p>
                </li>
            ))}
        </ul>
    );
}

function CodeBlock({ code, label = 'JSON' }) {
    return (
        <div className="docs-code overflow-hidden rounded-xl">
            <div className="docs-hairline flex items-center justify-between border-b px-3.5 py-2">
                <span className="docs-subtle font-mono text-[11px]">{label}</span>
                <CopyButton value={code} />
            </div>
            <pre className="docs-url p-3.5 font-mono text-[12px] leading-relaxed">
                {code}
            </pre>
        </div>
    );
}

function UrlBlock({ label, value }) {
    return (
        <div className="docs-code overflow-hidden rounded-xl">
            <div className="docs-hairline flex items-center justify-between gap-2 border-b px-3.5 py-2">
                <span className="docs-subtle text-[10.5px] font-medium">{label}</span>
                <div className="flex items-center gap-0.5">
                    <CopyButton value={value} compact />
                    <a
                        href={value}
                        target="_blank"
                        rel="noopener noreferrer"
                        aria-label={'Open ' + label}
                        className="docs-action grid h-9 w-9 shrink-0 place-items-center rounded-lg active:scale-95"
                    >
                        <Icon name="external" className="h-4 w-4" />
                    </a>
                </div>
            </div>
            <pre className="docs-url p-3.5 font-mono text-[12px] leading-relaxed">
                {value}
            </pre>
        </div>
    );
}

function ToolPanel({ tool, tab, onTab }) {
    const requiredCount = tool.parameters.filter((p) => p.required).length;
    const panelId = 'panel-' + tool.name;

    return (
        <div className="docs-panel docs-hairline border-t px-4 pb-4 pt-3">
            <div
                role="tablist"
                aria-label={tool.name + ' details'}
                className="docs-inner grid grid-cols-3 gap-1 rounded-xl p-1"
            >
                {TOOL_TABS.map((item) => {
                    const active = tab === item.id;
                    return (
                        <button
                            key={item.id}
                            type="button"
                            role="tab"
                            id={'tab-' + tool.name + '-' + item.id}
                            aria-controls={panelId}
                            aria-selected={active}
                            tabIndex={active ? 0 : -1}
                            onClick={() => onTab(item.id)}
                            className={
                                'min-h-[40px] rounded-lg px-2 text-[12px] font-semibold transition-colors ' +
                                (active ? 'docs-tab-active' : 'docs-tab-idle')
                            }
                        >
                            {item.label}
                        </button>
                    );
                })}
            </div>

            <div id={panelId} role="tabpanel" aria-labelledby={'tab-' + tool.name + '-' + tab} className="mt-3.5">
                {tab === 'params' ? (
                    <>
                        <PanelMeta
                            left={countLabel(tool.parameters.length, 'field')}
                            right={requiredCount > 0 ? requiredCount + ' required' : 'all optional'}
                        />
                        <FieldList fields={tool.parameters} />
                    </>
                ) : null}
                {tab === 'example' ? (
                    <CodeBlock code={JSON.stringify(tool.example, null, 2)} label="arguments.json" />
                ) : null}
                {tab === 'response' ? (
                    <>
                        <PanelMeta
                            left={tool.response.kind}
                            right={countLabel(tool.response.fields.length, 'field')}
                        />
                        <FieldList fields={tool.response.fields} />
                    </>
                ) : null}
            </div>
        </div>
    );
}

function ToolRow({ tool, open, onToggle, tab, onTab }) {
    const panelId = 'tool-panel-' + tool.name;

    return (
        <li className={open ? 'docs-open' : ''}>
            <div className="px-4 pb-3 pt-3.5">
                <button
                    type="button"
                    onClick={onToggle}
                    aria-expanded={open}
                    aria-controls={panelId}
                    className="flex min-h-[44px] w-full items-center gap-3 text-left"
                >
                    <span
                        className={
                            'grid h-10 w-10 shrink-0 place-items-center rounded-xl ' +
                            (open ? 'docs-chip' : 'docs-inner docs-muted')
                        }
                    >
                        <Icon name={tool.icon} className="h-[18px] w-[18px]" />
                    </span>
                    <span className="min-w-0 flex-1">
                        <span className="flex items-center gap-2">
                            <code className="docs-ink truncate font-mono text-sm font-semibold">{tool.name}</code>
                            <span className="docs-subtle shrink-0 text-[11px]">
                                {countLabel(tool.parameters.length, 'param')}
                            </span>
                        </span>
                    </span>
                    <Chevron open={open} />
                </button>

                <p className={'docs-body mt-2 text-[13px] leading-relaxed ' + (open ? '' : 'line-clamp-2')}>
                    {tool.description}
                </p>

                <button
                    type="button"
                    onClick={onToggle}
                    aria-expanded={open}
                    aria-controls={panelId}
                    aria-label={open ? 'Tutup detail ' + tool.name : 'Baca selengkapnya ' + tool.name}
                    className="docs-link mt-1 inline-flex min-h-[32px] items-center gap-1 text-[11.5px] font-semibold"
                >
                    {open ? 'Tutup detail' : 'Selengkapnya'}
                </button>
            </div>

            <div id={panelId} aria-hidden={!open} className={'docs-collapse' + (open ? ' docs-collapse-open' : '')}>
                <div className="docs-collapse-inner">
                    <ToolPanel tool={tool} tab={tab} onTab={onTab} />
                </div>
            </div>
        </li>
    );
}

export default function DocsExplorer() {
    const [query, setQuery] = useState('');
    const [activeGenre, setActiveGenre] = useState(genres[0] ? genres[0].id : null);
    const [openGenre, setOpenGenre] = useState(null);
    const [openTool, setOpenTool] = useState(null);
    const [tab, setTab] = useState('params');
    const [openConnect, setOpenConnect] = useState(null);

    const normalizedQuery = query.trim().toLowerCase();

    // Browsing shows the single genre picked in the tab bar; searching spans every genre.
    const visibleGenres = useMemo(() => {
        return genres
            .filter((genre) => normalizedQuery !== '' || genre.id === activeGenre)
            .map((genre) => ({
                ...genre,
                tools: genre.tools.filter((tool) => matches(tool, genre, normalizedQuery)),
            }))
            .filter((genre) => genre.tools.length > 0);
    }, [activeGenre, normalizedQuery]);

    const visibleCount = visibleGenres.reduce((sum, genre) => sum + genre.tools.length, 0);
    const isFiltering = normalizedQuery !== '';

    // Genre cards stay closed by default; only entering a search auto-opens the
    // first matching genre once, so closing it manually mid-search sticks.
    const wasSearchingRef = useRef(false);
    useEffect(() => {
        if (normalizedQuery && !wasSearchingRef.current) {
            setOpenGenre(visibleGenres[0] ? visibleGenres[0].id : null);
        }
        wasSearchingRef.current = normalizedQuery !== '';
    }, [normalizedQuery, visibleGenres]);

    const toggleConnect = (id) => {
        setOpenConnect((prev) => (prev === id ? null : id));
    };

    // Tabs switch instantly: tapping the active tab again hides its genre right away.
    // Returns false when hidden so the caller skips scrolling to the section.
    const toggleGenreTab = (id) => {
        if (activeGenre === id) {
            setActiveGenre(null);
            setOpenGenre(null);
            setOpenTool(null);
            return false;
        }
        setActiveGenre(id);
        setOpenGenre(null);
        setOpenTool(null);
        return true;
    };

    const toggleTool = (id) => {
        setOpenTool((prev) => (prev === id ? null : id));
        setTab('params');
    };

    const resetFilters = () => {
        const firstGenre = genres[0] ? genres[0].id : null;
        setQuery('');
        setActiveGenre(firstGenre);
        setOpenGenre(null);
        setOpenTool(null);
    };

    const quickConnect = JSON.stringify(
        {
            mcpServers: Object.fromEntries(
                genres.map((genre) => ['puru-tools-mcp-' + genre.id, { url: BACKEND_URL + genre.endpoint }])
            ),
        },
        null,
        2
    );

    const endpointLinks = [
        ...genres.map((genre) => ({ label: genre.name + ' genre', value: BACKEND_URL + genre.endpoint })),
        { label: 'Health check', value: HEALTH_URL },
    ];

    return (
        <div className="docs-page docs-surface docs-shell -mx-4 -mt-6 max-w-2xl px-4 pt-5 md:mx-auto md:mt-0 md:px-6 md:pb-6 md:pt-6">
            {/* Compact app header */}
            <header className="mb-5 flex items-start gap-3">
                <div className="docs-chip grid h-12 w-12 shrink-0 place-items-center rounded-2xl">
                    <Icon name="server" className="h-5 w-5" />
                </div>
                <div className="min-w-0 flex-1">
                    <h1 className="docs-display docs-ink text-[26px] font-bold leading-tight tracking-tight">
                        Puru Tools MCP
                    </h1>
                    <p className="docs-muted mt-1 text-xs">
                        {countLabel(totalTools, 'tool')}, {countLabel(genres.length, 'genre')}, Streamable HTTP
                    </p>
                </div>
                <span className="docs-chip mt-1 shrink-0 rounded-full px-2 py-0.5 font-mono text-[10.5px]">
                    v0.1.0
                </span>
            </header>

            <p className="docs-muted mb-4 text-[13px] leading-relaxed">
                Swipe the genre tabs sideways. Tap a genre, then tap its card to expand the tools. Tap the active tab again to hide it.
            </p>

            {/* Search */}
            <div className="relative mb-4">
                <span className="docs-subtle pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2">
                    <Icon name="search" className="h-4 w-4" />
                </span>
                <label htmlFor="docs-search" className="sr-only">Search tools</label>
                <input
                    id="docs-search"
                    type="search"
                    value={query}
                    onChange={(e) => {
                        setQuery(e.target.value);
                        setOpenTool(null);
                    }}
                    placeholder="Search tools or parameters"
                    className="docs-search docs-input h-12 w-full rounded-xl pl-10 pr-10 text-sm"
                />
                {query ? (
                    <button
                        type="button"
                        onClick={() => {
                            setQuery('');
                            setOpenTool(null);
                        }}
                        aria-label="Clear search"
                        className="docs-action absolute right-2 top-1/2 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-lg"
                    >
                        <Icon name="x" className="h-4 w-4" />
                    </button>
                ) : null}
            </div>

            {/* Genre tabs: one tab per genre, swipe sideways when there are many */}
            <div className="docs-tabs -mx-4 mb-4 snap-x overflow-x-auto px-4 [overscroll-behavior-x:contain]">
                <div role="tablist" aria-label="Pilih genre" className="flex w-max min-w-full gap-2">
                    {genres.map((genre) => {
                        const active = activeGenre === genre.id;
                        return (
                            <button
                                key={genre.id}
                                type="button"
                                role="tab"
                                id={'genre-tab-' + genre.id}
                                aria-selected={active}
                                aria-controls={'genre-panel-' + genre.id}
                                onClick={(event) => {
                                    const shown = toggleGenreTab(genre.id);
                                    event.currentTarget.scrollIntoView({
                                        behavior: 'smooth',
                                        inline: 'center',
                                        block: 'nearest',
                                    });
                                    if (!shown) return;
                                    setTimeout(() => {
                                        const section = document.getElementById('genre-section-' + genre.id);
                                        if (section) section.scrollIntoView({ behavior: 'smooth', block: 'start' });
                                    }, 80);
                                }}
                                className={
                                    'inline-flex min-h-[44px] shrink-0 snap-start items-center gap-2 whitespace-nowrap rounded-full px-4 text-[13px] font-semibold transition-all active:scale-[0.97] ' +
                                    (active
                                        ? 'bg-[#db2777] text-white shadow-[0_8px_20px_rgba(219,39,119,0.35)]'
                                        : 'docs-chip-idle')
                                }
                            >
                                <Icon name={genre.icon} className="h-4 w-4" />
                                {genre.name}
                                <span
                                    className={
                                        'rounded-full px-1.5 py-0.5 text-[10px] font-bold ' +
                                        (active ? 'bg-white/20 text-white' : 'docs-inner docs-muted')
                                    }
                                >
                                    {genre.tools.length}
                                </span>
                            </button>
                        );
                    })}
                </div>
            </div>

            {/* Connection card lives below the genre sections so tab switches stay in view */}

            {isFiltering ? (
                <div className="mb-2.5 flex items-center justify-between gap-2 px-1">
                    <span className="docs-muted text-[11.5px]">{countLabel(visibleCount, 'tool')} found</span>
                    <button
                        type="button"
                        onClick={resetFilters}
                        className="docs-link text-[11.5px] font-semibold"
                    >
                        Reset
                    </button>
                </div>
            ) : null}

            {/* Genre sections */}
            {visibleGenres.length === 0 ? (
                normalizedQuery ? (
                    <section className={CARD_CLASS + ' p-6 text-center'}>
                        <div className="docs-inner docs-muted mx-auto mb-3 grid h-12 w-12 place-items-center rounded-2xl">
                            <Icon name="search" className="h-5 w-5" />
                        </div>
                        <h2 className="docs-display docs-ink text-lg font-semibold">No tools found</h2>
                        <p className="docs-muted mt-1 text-[12px]">Try another keyword or genre.</p>
                        <button
                            type="button"
                            onClick={resetFilters}
                            className="docs-chip docs-chip-button mt-4 inline-flex min-h-[42px] items-center gap-2 rounded-xl px-4 text-[12px] font-semibold active:scale-[0.98]"
                        >
                            <Icon name="rotate" className="h-3.5 w-3.5" />
                            Reset filter
                        </button>
                    </section>
                ) : null
            ) : (
                <div className="space-y-4">
                    {visibleGenres.map((genre) => {
                        const genreIndex = genres.findIndex((g) => g.id === genre.id);
                        const genreOpen = openGenre === genre.id;
                        const panelId = 'genre-panel-' + genre.id;
                        return (
                            <section
                                key={genre.id}
                                id={'genre-section-' + genre.id}
                                aria-label={genre.name + ' tools'}
                                className={CARD_CLASS + ' scroll-mt-16 md:scroll-mt-24'}
                            >
                                <button
                                    type="button"
                                    onClick={() => setOpenGenre((prev) => (prev === genre.id ? null : genre.id))}
                                    aria-expanded={genreOpen}
                                    aria-controls={panelId}
                                    className="flex min-h-[68px] w-full items-center gap-3 px-4 py-3.5 text-left transition-colors active:bg-[rgba(236,72,153,0.06)]"
                                >
                                    <span className="docs-chip grid h-10 w-10 shrink-0 place-items-center rounded-xl">
                                        <Icon name={genre.icon} className="h-[18px] w-[18px]" />
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="flex items-center gap-2">
                                            <span className="docs-subtle font-mono text-[10px]">{pad2(genreIndex + 1)}</span>
                                            <span className="docs-display docs-ink text-[17px] font-semibold">{genre.name}</span>
                                            <span className="docs-inner docs-muted rounded-full px-1.5 py-0.5 text-[9.5px] font-semibold">
                                                {countLabel(genre.tools.length, 'tool')}
                                            </span>
                                        </span>
                                        <span className="docs-muted mt-0.5 block text-[12px] leading-relaxed">
                                            {genre.description}
                                        </span>
                                    </span>
                                    <Chevron open={genreOpen} />
                                </button>

                                <div
                                    id={panelId}
                                    aria-hidden={!genreOpen}
                                    className={'docs-collapse' + (genreOpen ? ' docs-collapse-open' : '')}
                                >
                                    <div className="docs-collapse-inner">
                                        <div className="docs-hairline border-b p-3.5">
                                            <UrlBlock label="Genre endpoint" value={BACKEND_URL + genre.endpoint} />
                                        </div>
                                        <ul className="docs-stack">
                                            {genre.tools.map((tool) => (
                                                <ToolRow
                                                    key={tool.name}
                                                    tool={tool}
                                                    open={openTool === genre.id + ':' + tool.name}
                                                    onToggle={() => toggleTool(genre.id + ':' + tool.name)}
                                                    tab={tab}
                                                    onTab={setTab}
                                                />
                                            ))}
                                        </ul>
                                    </div>
                                </div>
                            </section>
                        );
                    })}
                </div>
            )}

            {/* Connection: both rows collapsed by default, placed below the tools */}
            {!isFiltering ? (
                <section className={CARD_CLASS + ' docs-stack mt-5'}>
                    <Disclosure
                        id="connect-endpoints"
                        icon="link"
                        title="Endpoints"
                        meta={countLabel(endpointLinks.length, 'route') + ', full URLs'}
                        open={openConnect === 'endpoints'}
                        onToggle={() => toggleConnect('endpoints')}
                    >
                        <div className="space-y-2.5">
                            {endpointLinks.map((row) => (
                                <UrlBlock key={row.label} label={row.label} value={row.value} />
                            ))}
                        </div>
                    </Disclosure>
                    <Disclosure
                        id="connect-config"
                        icon="code"
                        title="Client config"
                        meta="Copy-paste JSON"
                        open={openConnect === 'config'}
                        onToggle={() => toggleConnect('config')}
                    >
                        <CodeBlock code={quickConnect} label="mcp.json" />
                    </Disclosure>
                </section>
            ) : null}

            {/* About, also collapsed to avoid a wall of notes */}
            {!isFiltering ? (
                <section className={CARD_CLASS + ' mt-5'}>
                    <Disclosure
                        id="docs-about"
                        icon="info"
                        title="About"
                        meta="Server notes"
                        open={openConnect === 'about'}
                        onToggle={() => toggleConnect('about')}
                    >
                        <p className="docs-body text-[12.5px] leading-relaxed">
                            Tool descriptions are written in English. Genre endpoints are mounted automatically from the server registry, so a
                            new genre only needs a{' '}
                            <code className="docs-inline-code rounded px-1 py-0.5 font-mono text-[11px]">
                                genre_&lt;name&gt;.go
                            </code>{' '}
                            file.
                        </p>
                    </Disclosure>
                </section>
            ) : null}
        </div>
    );
}
