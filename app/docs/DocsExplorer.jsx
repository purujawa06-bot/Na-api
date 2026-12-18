'use client';

import React, { useEffect, useMemo, useState } from 'react';

const BACKEND_URL = 'https://na-api-nue-api-e7bfd3f4.koyeb.app';
const MCP_URL = BACKEND_URL + '/mcp';
const HEALTH_URL = BACKEND_URL + '/healthz';

// Genre = tool category. Add new tools under the matching genre;
// the server mounts /mcp/<genre> automatically from its registry.
const genres = [
    {
        id: 'web',
        name: 'Web',
        icon: 'fa-globe',
        endpoint: '/mcp/web',
        description: 'Fetch and read content from the public web, and embed files.',
        tools: [
            {
                name: 'web_fetch',
                description: 'Fetch content from a URL. Returns paged content as text or raw HTML. Use get_file to embed files.',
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
                name: 'get_file',
                description: 'Download a file from a URL and embed it in the result (image, audio, or generic file resource). Use web_fetch for text/HTML pages.',
                parameters: [
                    { name: 'url', type: 'string', required: true, description: 'The HTTP or HTTPS URL of the file to embed.' },
                ],
                example: {
                    url: 'https://example.com/file.pdf',
                },
                response: {
                    kind: 'Content blocks (no structured output)',
                    fields: [
                        { name: '[1] TextContent', type: 'metadata JSON', description: 'File metadata as JSON text: url, name, mime_type, size_bytes.' },
                        { name: '[2] ImageContent', type: 'image/*', description: 'Embedded image data when the file is an image.' },
                        { name: '[2] AudioContent', type: 'audio/*', description: 'Embedded audio data when the file is audio.' },
                        { name: '[2] EmbeddedResource', type: 'other files', description: 'Generic embedded file blob (URI, mimeType, blob). Max 5 MiB.' },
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
        <i
            className={'fas fa-chevron-down shrink-0 text-[10px] text-zinc-500 transition-transform duration-200 ' + (open ? 'rotate-180' : '')}
            aria-hidden="true"
        ></i>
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
                    ? 'grid h-8 w-8 shrink-0 place-items-center rounded-lg text-zinc-500 transition-colors hover:bg-white/[0.06] hover:text-zinc-200 active:scale-95'
                    : 'inline-flex min-h-[28px] items-center gap-1.5 rounded-md px-2 text-[10px] font-semibold text-zinc-400 transition-colors hover:bg-white/[0.06] hover:text-zinc-200 active:scale-95'
            }
        >
            <i className={'fas ' + (copied ? 'fa-check text-pink-400' : 'fa-copy') + ' text-[10px]'} aria-hidden="true"></i>
            {compact ? null : <span>{copied ? 'Copied' : 'Copy'}</span>}
        </button>
    );
}

function Disclosure({ id, icon, title, meta, open, onToggle, children, accent = false }) {
    return (
        <div>
            <button
                type="button"
                onClick={onToggle}
                aria-expanded={open}
                aria-controls={id}
                className="flex min-h-[56px] w-full items-center gap-3 px-4 py-3 text-left transition-colors active:bg-white/[0.03]"
            >
                <span
                    className={
                        'grid h-8 w-8 shrink-0 place-items-center rounded-lg border ' +
                        (accent
                            ? 'border-pink-500/20 bg-pink-500/10 text-pink-400'
                            : 'border-white/[0.06] bg-white/[0.03] text-zinc-500')
                    }
                >
                    <i className={'fas ' + icon + ' text-[12px]'} aria-hidden="true"></i>
                </span>
                <span className="min-w-0 flex-1">
                    <span className="block text-[13px] font-semibold text-zinc-100">{title}</span>
                    {meta ? <span className="mt-0.5 block truncate text-[11px] text-zinc-500">{meta}</span> : null}
                </span>
                <Chevron open={open} />
            </button>
            {open ? (
                <div id={id} className="docs-panel px-4 pb-4">
                    {children}
                </div>
            ) : null}
        </div>
    );
}

function PanelMeta({ left, right }) {
    return (
        <div className="mb-2 flex items-center justify-between gap-2 px-0.5">
            <span className="text-[10px] font-medium text-zinc-500">{left}</span>
            {right ? <span className="shrink-0 text-[10px] text-zinc-600">{right}</span> : null}
        </div>
    );
}

function FieldList({ fields }) {
    return (
        <ul className="overflow-hidden rounded-xl border border-white/[0.06] bg-white/[0.02]">
            {fields.map((field, index) => (
                <li key={field.name + '-' + index} className="border-b border-white/[0.05] px-3.5 py-3 last:border-b-0">
                    <div className="flex items-start justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                            <code className="break-all font-mono text-[12px] font-medium text-zinc-200">{field.name}</code>
                            {field.required === true ? (
                                <span className="text-[9px] font-bold uppercase tracking-wider text-pink-400">required</span>
                            ) : null}
                        </div>
                        <span className="shrink-0 rounded-md bg-white/[0.04] px-1.5 py-0.5 font-mono text-[10px] text-zinc-500">
                            {field.type}
                        </span>
                    </div>
                    <p className="mt-1 text-[11.5px] leading-relaxed text-zinc-400">{field.description}</p>
                </li>
            ))}
        </ul>
    );
}

function CodeBlock({ code, label = 'JSON' }) {
    return (
        <div className="overflow-hidden rounded-xl border border-white/[0.06] bg-black/30">
            <div className="flex items-center justify-between border-b border-white/[0.05] px-3 py-1.5">
                <span className="font-mono text-[10px] text-zinc-500">{label}</span>
                <CopyButton value={code} />
            </div>
            <pre className="overflow-x-auto p-3 font-mono text-[11px] leading-relaxed text-zinc-300">{code}</pre>
        </div>
    );
}

function EndpointRow({ label, value }) {
    return (
        <div className="flex items-center gap-1 px-3.5 py-2.5">
            <div className="min-w-0 flex-1">
                <p className="text-[10px] font-medium text-zinc-500">{label}</p>
                <p className="mt-0.5 truncate font-mono text-[11px] text-zinc-300">{value}</p>
            </div>
            <CopyButton value={value} compact />
            <a
                href={value}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={'Open ' + label}
                className="grid h-8 w-8 shrink-0 place-items-center rounded-lg text-zinc-500 transition-colors hover:bg-white/[0.06] hover:text-zinc-200 active:scale-95"
            >
                <i className="fas fa-arrow-up-right-from-square text-[10px]" aria-hidden="true"></i>
            </a>
        </div>
    );
}

function ToolPanel({ tool, tab, onTab }) {
    const requiredCount = tool.parameters.filter((p) => p.required).length;
    const panelId = 'panel-' + tool.name;

    return (
        <div className="docs-panel px-4 pb-4">
            <p className="mb-3 text-[11.5px] leading-relaxed text-zinc-400">{tool.description}</p>

            <div
                role="tablist"
                aria-label={tool.name + ' details'}
                className="grid grid-cols-3 gap-1 rounded-xl border border-white/[0.05] bg-black/20 p-1"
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
                                'min-h-[34px] rounded-lg px-2 text-[11px] font-semibold transition-colors ' +
                                (active
                                    ? 'bg-white/[0.08] text-zinc-100 shadow-sm'
                                    : 'text-zinc-500 hover:text-zinc-300')
                            }
                        >
                            {item.label}
                        </button>
                    );
                })}
            </div>

            <div id={panelId} role="tabpanel" aria-labelledby={'tab-' + tool.name + '-' + tab} className="mt-3">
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
        <li>
            <button
                type="button"
                onClick={onToggle}
                aria-expanded={open}
                aria-controls={panelId}
                className="flex min-h-[56px] w-full items-center gap-3 px-4 py-3 text-left transition-colors active:bg-white/[0.03]"
            >
                <span
                    className={
                        'grid h-8 w-8 shrink-0 place-items-center rounded-lg border ' +
                        (open
                            ? 'border-pink-500/20 bg-pink-500/10 text-pink-400'
                            : 'border-white/[0.06] bg-white/[0.03] text-zinc-500')
                    }
                >
                    <i className="fas fa-code text-[12px]" aria-hidden="true"></i>
                </span>
                <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-2">
                        <code className="truncate font-mono text-[13px] font-semibold text-zinc-100">{tool.name}</code>
                        <span className="shrink-0 text-[10px] text-zinc-600">{countLabel(tool.parameters.length, 'param')}</span>
                    </span>
                    <span className="mt-0.5 block truncate text-[11px] text-zinc-500">{tool.description}</span>
                </span>
                <Chevron open={open} />
            </button>
            {open ? (
                <div id={panelId}>
                    <ToolPanel tool={tool} tab={tab} onTab={onTab} />
                </div>
            ) : null}
        </li>
    );
}

export default function DocsExplorer() {
    const [query, setQuery] = useState('');
    const [activeGenre, setActiveGenre] = useState('all');
    const [openGenre, setOpenGenre] = useState(genres[0] ? genres[0].id : null);
    const [openTool, setOpenTool] = useState(null);
    const [tab, setTab] = useState('params');
    const [openConnect, setOpenConnect] = useState(null);

    const normalizedQuery = query.trim().toLowerCase();

    const visibleGenres = useMemo(() => {
        return genres
            .filter((genre) => activeGenre === 'all' || genre.id === activeGenre)
            .map((genre) => ({
                ...genre,
                tools: genre.tools.filter((tool) => matches(tool, genre, normalizedQuery)),
            }))
            .filter((genre) => genre.tools.length > 0);
    }, [activeGenre, normalizedQuery]);

    const visibleCount = visibleGenres.reduce((sum, genre) => sum + genre.tools.length, 0);
    const isFiltering = normalizedQuery !== '' || activeGenre !== 'all';

    // When a search starts, make sure the matching genre is expanded so
    // results are visible even if the user had collapsed it earlier.
    useEffect(() => {
        if (!normalizedQuery) return;
        setOpenGenre((prev) => {
            if (visibleGenres.some((genre) => genre.id === prev)) return prev;
            return visibleGenres[0] ? visibleGenres[0].id : null;
        });
    }, [normalizedQuery, visibleGenres]);

    const toggleConnect = (id) => {
        setOpenConnect((prev) => (prev === id ? null : id));
    };

    const selectGenre = (id) => {
        setActiveGenre(id);
        setOpenGenre(id === 'all' ? (genres[0] ? genres[0].id : null) : id);
        setOpenTool(null);
    };

    const toggleTool = (id) => {
        setOpenTool((prev) => (prev === id ? null : id));
        setTab('params');
    };

    const resetFilters = () => {
        setQuery('');
        setActiveGenre('all');
        setOpenTool(null);
    };

    const quickConnect = JSON.stringify(
        {
            mcpServers: {
                'puru-tools-mcp': { url: MCP_URL },
                'puru-tools-mcp-web': { url: MCP_URL.replace('/mcp', '/mcp/web') },
            },
        },
        null,
        2
    );

    const endpointLinks = [
        { label: 'All genres', value: MCP_URL },
        { label: 'Web genre', value: BACKEND_URL + '/mcp/web' },
        { label: 'Health check', value: HEALTH_URL },
    ];

    return (
        <div className="mx-auto max-w-2xl animate-fade-in pb-4">
            {/* Compact app header */}
            <header className="mb-4 flex items-start gap-3">
                <div className="grid h-11 w-11 shrink-0 place-items-center rounded-2xl border border-pink-500/20 bg-pink-500/10 text-pink-400">
                    <i className="fas fa-cubes text-lg" aria-hidden="true"></i>
                </div>
                <div className="min-w-0 flex-1">
                    <h1 className="text-lg font-bold leading-tight tracking-tight text-zinc-100">Puru Tools MCP</h1>
                    <p className="mt-0.5 text-[11px] text-zinc-500">
                        {countLabel(totalTools, 'tool')} · {countLabel(genres.length, 'genre')} · Streamable HTTP
                    </p>
                </div>
                <span className="mt-0.5 shrink-0 rounded-full border border-white/[0.06] bg-white/[0.03] px-2 py-0.5 font-mono text-[10px] text-zinc-400">
                    v0.1.0
                </span>
            </header>

            <p className="mb-4 text-[12px] leading-relaxed text-zinc-500">
                Browse tools by genre. Tap a section to expand it, then switch tabs to inspect parameters, examples, and responses.
            </p>

            {/* Search */}
            <div className="relative mb-3">
                <i
                    className="fas fa-magnifying-glass absolute left-3.5 top-1/2 -translate-y-1/2 text-[12px] text-zinc-500"
                    aria-hidden="true"
                ></i>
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
                    className="docs-search h-11 w-full rounded-xl border border-white/[0.06] bg-white/[0.03] pl-9 pr-9 text-[13px] text-zinc-100 outline-none transition-colors placeholder:text-zinc-600 focus:border-pink-500/30 focus:bg-white/[0.05]"
                />
                {query ? (
                    <button
                        type="button"
                        onClick={() => {
                            setQuery('');
                            setOpenTool(null);
                        }}
                        aria-label="Clear search"
                        className="absolute right-2 top-1/2 grid h-7 w-7 -translate-y-1/2 place-items-center rounded-md text-zinc-500 transition-colors hover:bg-white/[0.06] hover:text-zinc-300"
                    >
                        <i className="fas fa-xmark text-[11px]" aria-hidden="true"></i>
                    </button>
                ) : null}
            </div>

            {/* Genre filter: only useful when more than one genre exists */}
            {genres.length > 1 ? (
                <div className="-mx-1 mb-3 flex gap-2 overflow-x-auto px-1 pb-1" role="group" aria-label="Filter by genre">
                    <button
                        type="button"
                        onClick={() => selectGenre('all')}
                        aria-pressed={activeGenre === 'all'}
                        className={
                            'shrink-0 rounded-full border px-3 py-1.5 text-[11px] font-semibold transition-colors ' +
                            (activeGenre === 'all'
                                ? 'border-pink-500/30 bg-pink-500/[0.15] text-pink-300'
                                : 'border-white/[0.06] bg-white/[0.03] text-zinc-400 hover:text-zinc-200')
                        }
                    >
                        All ({totalTools})
                    </button>
                    {genres.map((genre) => (
                        <button
                            key={genre.id}
                            type="button"
                            onClick={() => selectGenre(genre.id)}
                            aria-pressed={activeGenre === genre.id}
                            className={
                                'inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1.5 text-[11px] font-semibold transition-colors ' +
                                (activeGenre === genre.id
                                    ? 'border-pink-500/30 bg-pink-500/[0.15] text-pink-300'
                                    : 'border-white/[0.06] bg-white/[0.03] text-zinc-400 hover:text-zinc-200')
                            }
                        >
                            <i className={'fas ' + genre.icon + ' text-[10px]'} aria-hidden="true"></i>
                            {genre.name} ({genre.tools.length})
                        </button>
                    ))}
                </div>
            ) : null}

            {/* Connection: both rows collapsed by default to keep the first screen short */}
            {!isFiltering ? (
                <section className="mb-4 overflow-hidden rounded-2xl border border-white/[0.06] bg-card">
                    <Disclosure
                        id="connect-endpoints"
                        icon="fa-link"
                        title="Endpoints"
                        meta={countLabel(endpointLinks.length, 'route')}
                        open={openConnect === 'endpoints'}
                        onToggle={() => toggleConnect('endpoints')}
                    >
                        <div className="overflow-hidden rounded-xl border border-white/[0.06] bg-white/[0.02]">
                            {endpointLinks.map((row, index) => (
                                <div key={row.label} className={index > 0 ? 'border-t border-white/[0.05]' : ''}>
                                    <EndpointRow label={row.label} value={row.value} />
                                </div>
                            ))}
                        </div>
                    </Disclosure>
                    <div className="h-px bg-white/[0.05]"></div>
                    <Disclosure
                        id="connect-config"
                        icon="fa-terminal"
                        title="Client config"
                        meta="mcp.json · copy and paste"
                        open={openConnect === 'config'}
                        onToggle={() => toggleConnect('config')}
                    >
                        <CodeBlock code={quickConnect} label="mcp.json" />
                    </Disclosure>
                </section>
            ) : null}

            {isFiltering ? (
                <div className="mb-2 flex items-center justify-between gap-2 px-1">
                    <span className="text-[11px] text-zinc-500">{countLabel(visibleCount, 'tool')} found</span>
                    <button
                        type="button"
                        onClick={resetFilters}
                        className="text-[11px] font-semibold text-pink-400 transition-colors hover:text-pink-300"
                    >
                        Reset
                    </button>
                </div>
            ) : null}

            {/* Genre sections */}
            {visibleGenres.length === 0 ? (
                <section className="rounded-2xl border border-white/[0.06] bg-card p-6 text-center">
                    <div className="mx-auto mb-3 grid h-11 w-11 place-items-center rounded-2xl border border-white/[0.06] bg-white/[0.03] text-zinc-500">
                        <i className="fas fa-magnifying-glass" aria-hidden="true"></i>
                    </div>
                    <h2 className="text-sm font-semibold text-zinc-100">No tools found</h2>
                    <p className="mt-1 text-[11px] text-zinc-500">Try another keyword or genre.</p>
                    <button
                        type="button"
                        onClick={resetFilters}
                        className="mt-4 inline-flex min-h-[40px] items-center gap-2 rounded-xl bg-pink-600 px-4 text-[12px] font-semibold text-white transition-colors hover:bg-pink-500 active:scale-[0.98]"
                    >
                        <i className="fas fa-rotate-left text-[10px]" aria-hidden="true"></i>
                        Reset filter
                    </button>
                </section>
            ) : (
                <div className="space-y-3">
                    {visibleGenres.map((genre) => {
                        const genreIndex = genres.findIndex((g) => g.id === genre.id);
                        const genreOpen = openGenre === genre.id;
                        const headingId = 'genre-' + genre.id;
                        return (
                            <section
                                key={genre.id}
                                aria-labelledby={headingId}
                                className="overflow-hidden rounded-2xl border border-white/[0.06] bg-card"
                            >
                                <button
                                    type="button"
                                    onClick={() => setOpenGenre((prev) => (prev === genre.id ? null : genre.id))}
                                    aria-expanded={genreOpen}
                                    aria-controls={headingId + '-panel'}
                                    className="flex min-h-[64px] w-full items-center gap-3 px-4 py-3.5 text-left transition-colors active:bg-white/[0.03]"
                                >
                                    <span className="grid h-9 w-9 shrink-0 place-items-center rounded-xl border border-pink-500/20 bg-pink-500/10 text-pink-400">
                                        <i className={'fas ' + genre.icon + ' text-sm'} aria-hidden="true"></i>
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="flex items-center gap-2">
                                            <span className="font-mono text-[10px] text-zinc-600">{pad2(genreIndex + 1)}</span>
                                            <h2 id={headingId} className="text-sm font-bold text-zinc-100">{genre.name}</h2>
                                            <span className="rounded-full border border-white/[0.06] bg-white/[0.03] px-1.5 py-0.5 text-[9px] font-semibold text-zinc-500">
                                                {countLabel(genre.tools.length, 'tool')}
                                            </span>
                                        </span>
                                        <span className="mt-0.5 block truncate text-[11px] text-zinc-500">{genre.description}</span>
                                    </span>
                                    <Chevron open={genreOpen} />
                                </button>

                                {genreOpen ? (
                                    <div id={headingId + '-panel'} className="docs-panel border-t border-white/[0.06]">
                                        <div className="flex items-center gap-2 border-b border-white/[0.05] bg-white/[0.02] px-4 py-2">
                                            <i className="fas fa-link text-[9px] text-zinc-600" aria-hidden="true"></i>
                                            <code className="min-w-0 flex-1 truncate font-mono text-[10px] text-zinc-400">
                                                {BACKEND_URL + genre.endpoint}
                                            </code>
                                            <CopyButton value={BACKEND_URL + genre.endpoint} compact />
                                        </div>
                                        <ul className="divide-y divide-white/[0.05]">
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
                                ) : null}
                            </section>
                        );
                    })}
                </div>
            )}

            {/* About, also collapsed to avoid a wall of notes */}
            {!isFiltering ? (
                <section className="mt-4 overflow-hidden rounded-2xl border border-white/[0.06] bg-card">
                    <Disclosure
                        id="docs-about"
                        icon="fa-circle-info"
                        title="About"
                        meta="Server notes"
                        open={openConnect === 'about'}
                        onToggle={() => toggleConnect('about')}
                    >
                        <p className="text-[11.5px] leading-relaxed text-zinc-400">
                            Tool descriptions are written in English. Genre endpoints are mounted automatically from the server registry, so a
                            new genre only needs a{' '}
                            <code className="rounded bg-white/[0.06] px-1 py-0.5 font-mono text-[10px] text-zinc-300">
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
