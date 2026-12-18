'use client';

import React, { useMemo, useState } from 'react';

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

function pad2(n) {
    return String(n).padStart(2, '0');
}

function Chip({ children, tone = 'muted' }) {
    const toneClass = tone === 'green'
        ? 'bg-emerald-500/10 text-emerald-300 border-emerald-500/20'
        : tone === 'amber'
            ? 'bg-amber-500/10 text-amber-300 border-amber-500/20'
            : tone === 'accent'
                ? 'bg-accent/10 text-accent border-accent/20'
                : 'bg-white/5 text-secondary border-default';
    return (
        <span className={'inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[10px] font-bold uppercase tracking-wider border whitespace-nowrap ' + toneClass}>
            {children}
        </span>
    );
}

function SectionLabel({ index, title, meta }) {
    return (
        <div className="flex items-center justify-between gap-3 mb-2.5">
            <h4 className="flex items-center gap-2 text-[11px] font-bold text-muted uppercase tracking-widest">
                <span className="font-mono text-accent">{index}</span>
                {title}
            </h4>
            {meta ? <span className="text-[11px] text-muted">{meta}</span> : null}
        </div>
    );
}

function FieldList({ fields }) {
    return (
        <ul className="rounded-xl border border-default overflow-hidden">
            {fields.map((field) => (
                <li key={field.name} className="px-3.5 py-3 border-b border-default last:border-b-0 bg-white/[0.015]">
                    <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5">
                        <code className="font-mono text-sm text-accent break-all">{field.name}</code>
                        <Chip>{field.type}</Chip>
                        {field.required === true ? <Chip tone="amber">required</Chip> : null}
                        {field.required === false ? <Chip>optional</Chip> : null}
                    </div>
                    <p className="text-xs text-secondary leading-relaxed mt-1.5">{field.description}</p>
                </li>
            ))}
        </ul>
    );
}

function CodeBlock({ code }) {
    return (
        <pre className="text-xs text-gray-300 bg-black/30 border border-default rounded-xl p-3.5 overflow-x-auto leading-relaxed">{code}</pre>
    );
}

function ToolCard({ tool, genre, open, onToggle }) {
    const requiredCount = tool.parameters.filter((p) => p.required).length;
    const panelId = 'tool-' + genre.id + '-' + tool.name;

    return (
        <article className="native-card overflow-hidden">
            <button
                type="button"
                onClick={onToggle}
                aria-expanded={open}
                aria-controls={panelId}
                className="w-full text-left p-4 sm:p-5 flex items-start gap-3 min-h-[44px]"
            >
                <span className="flex-1 min-w-0">
                    <span className="flex flex-wrap items-center gap-2">
                        <code className="font-mono text-base font-bold text-primary break-all">{tool.name}</code>
                        <Chip>{genre.name}</Chip>
                        <Chip>{tool.parameters.length} param{tool.parameters.length === 1 ? '' : 's'}</Chip>
                        {requiredCount > 0 ? <Chip tone="amber">{requiredCount} required</Chip> : null}
                    </span>
                    <span className="block text-sm text-secondary leading-relaxed mt-1.5">{tool.description}</span>
                </span>
                <i
                    className={'fas fa-chevron-down text-accent text-xs mt-1.5 shrink-0 transition-transform duration-200 ' + (open ? 'rotate-180' : '')}
                    aria-hidden="true"
                ></i>
            </button>

            {open ? (
                <div id={panelId} className="px-4 sm:px-5 pb-4 sm:pb-5">
                    <div className="border-t border-default pt-4">
                        <SectionLabel index="01" title="Parameters" meta={tool.parameters.length + ' field' + (tool.parameters.length === 1 ? '' : 's')} />
                        <FieldList fields={tool.parameters} />
                    </div>

                    <div className="border-t border-default pt-4 mt-4">
                        <SectionLabel index="02" title="Example Input" />
                        <CodeBlock code={JSON.stringify(tool.example, null, 2)} />
                    </div>

                    <div className="border-t border-default pt-4 mt-4">
                        <SectionLabel index="03" title="Response" meta={tool.response.kind} />
                        <FieldList fields={tool.response.fields} />
                    </div>
                </div>
            ) : null}
        </article>
    );
}

function matches(tool, genre, query) {
    if (!query) return true;
    const haystack = [
        tool.name,
        tool.description,
        genre.name,
        genre.id,
        ...tool.parameters.map((p) => p.name),
    ].join(' ').toLowerCase();
    return haystack.includes(query);
}

export default function DocsExplorer() {
    const [query, setQuery] = useState('');
    const [activeGenre, setActiveGenre] = useState('all');
    const [collapsed, setCollapsed] = useState(() => new Set());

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

    const toggleTool = (id) => {
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(id)) {
                next.delete(id);
            } else {
                next.add(id);
            }
            return next;
        });
    };

    const resetFilters = () => {
        setQuery('');
        setActiveGenre('all');
    };

    const quickConnect = JSON.stringify({
        mcpServers: {
            'puru-tools-mcp': { url: MCP_URL },
            'puru-tools-mcp-web': { url: MCP_URL.replace('/mcp', '/mcp/web') },
        },
    }, null, 2);

    const endpointLinks = [
        { label: 'MCP endpoint (all genres)', value: MCP_URL },
        { label: 'Web genre', value: MCP_URL.replace('/mcp', '/mcp/web') },
        { label: 'Health check', value: HEALTH_URL },
    ];

    return (
        <div className="pb-6 animate-fade-in">
            {/* Header */}
            <header className="mb-5 pt-2">
                <div className="flex flex-wrap items-center gap-2 mb-3">
                    <Chip tone="accent">MCP Server</Chip>
                    <Chip tone="green">v0.1.0</Chip>
                    <Chip>{totalTools} tool{totalTools === 1 ? '' : 's'}</Chip>
                    <Chip>{genres.length} genre{genres.length === 1 ? '' : 's'}</Chip>
                </div>
                <h1 className="text-2xl sm:text-3xl font-extrabold text-primary tracking-tight mb-2">Puru Tools MCP</h1>
                <p className="text-secondary text-sm leading-relaxed max-w-2xl">
                    MCP server documentation, organized by genre. Connect your MCP client to an endpoint below and use the available tools.
                </p>
            </header>

            {/* Endpoints */}
            <section className="native-card p-4 sm:p-5 mb-4" aria-label="Endpoints">
                <SectionLabel index="A" title="Endpoints" meta="Streamable HTTP" />
                <dl>
                    {endpointLinks.map((row) => (
                        <div key={row.label} className="flex flex-col sm:flex-row sm:items-center gap-1 sm:gap-4 py-2.5 border-b border-default last:border-b-0">
                            <dt className="text-xs font-bold text-muted uppercase tracking-wider sm:w-52 shrink-0">{row.label}</dt>
                            <dd className="min-w-0">
                                <a
                                    href={row.value}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    className="font-mono text-sm text-accent break-all hover:underline"
                                >
                                    {row.value}
                                </a>
                            </dd>
                        </div>
                    ))}
                </dl>
            </section>

            {/* Quick connect */}
            <section className="native-card p-4 sm:p-5 mb-5" aria-label="Quick connect">
                <SectionLabel index="B" title="Quick Connect" meta="MCP client config" />
                <CodeBlock code={quickConnect} />
            </section>

            {/* Toolbar: search + genre filter (sticky, mobile friendly) */}
            <div className="sticky top-3 md:top-24 z-30 mb-5 rounded-2xl border border-default bg-card/95 backdrop-blur-md p-3 shadow-lg">
                <label htmlFor="docs-search" className="sr-only">Search tools</label>
                <div className="relative">
                    <i className="fas fa-search absolute left-3.5 top-1/2 -translate-y-1/2 text-muted text-sm" aria-hidden="true"></i>
                    <input
                        id="docs-search"
                        type="search"
                        value={query}
                        onChange={(e) => setQuery(e.target.value)}
                        placeholder="Search tools, params, genres..."
                        className="w-full min-h-[44px] rounded-xl bg-input/60 border border-default pl-10 pr-10 py-2.5 text-sm text-primary placeholder:text-muted outline-none focus:border-accent/50"
                    />
                    {query ? (
                        <button
                            type="button"
                            onClick={() => setQuery('')}
                            aria-label="Clear search"
                            className="absolute right-2 top-1/2 -translate-y-1/2 w-8 h-8 rounded-lg flex items-center justify-center text-muted hover:text-primary"
                        >
                            <i className="fas fa-times text-xs" aria-hidden="true"></i>
                        </button>
                    ) : null}
                </div>

                <div className="mt-3 flex gap-2 overflow-x-auto pb-1 -mx-1 px-1" role="group" aria-label="Filter by genre">
                    <button
                        type="button"
                        onClick={() => setActiveGenre('all')}
                        aria-pressed={activeGenre === 'all'}
                        className={'shrink-0 min-h-[40px] px-3.5 rounded-full border text-xs font-bold transition-colors ' + (activeGenre === 'all'
                            ? 'bg-accent text-white border-accent'
                            : 'bg-white/5 text-secondary border-default hover:text-primary')}
                    >
                        All Genres ({totalTools})
                    </button>
                    {genres.map((genre) => (
                        <button
                            key={genre.id}
                            type="button"
                            onClick={() => setActiveGenre(genre.id)}
                            aria-pressed={activeGenre === genre.id}
                            className={'shrink-0 min-h-[40px] inline-flex items-center gap-1.5 px-3.5 rounded-full border text-xs font-bold transition-colors ' + (activeGenre === genre.id
                                ? 'bg-accent text-white border-accent'
                                : 'bg-white/5 text-secondary border-default hover:text-primary')}
                        >
                            <i className={'fas ' + genre.icon} aria-hidden="true"></i>
                            {genre.name} ({genre.tools.length})
                        </button>
                    ))}
                </div>

                {isFiltering ? (
                    <p className="text-[11px] text-muted mt-2 px-1">
                        Showing {visibleCount} of {totalTools} tool{totalTools === 1 ? '' : 's'}
                    </p>
                ) : null}
            </div>

            {/* Genre sections */}
            {visibleGenres.length === 0 ? (
                <section className="native-card p-6 text-center">
                    <div className="w-12 h-12 mx-auto mb-3 rounded-2xl bg-accent/10 border border-accent/20 flex items-center justify-center text-accent">
                        <i className="fas fa-search" aria-hidden="true"></i>
                    </div>
                    <h2 className="text-base font-bold text-primary mb-1">No tools found</h2>
                    <p className="text-sm text-secondary mb-4">Nothing matches your current search and genre filter.</p>
                    <button
                        type="button"
                        onClick={resetFilters}
                        className="min-h-[44px] inline-flex items-center gap-2 bg-accent hover:bg-accent-hover text-white text-sm font-bold px-5 rounded-xl transition-colors"
                    >
                        <i className="fas fa-rotate-left text-xs" aria-hidden="true"></i>
                        Reset filter
                    </button>
                </section>
            ) : (
                <div className="space-y-10">
                    {visibleGenres.map((genre) => {
                        const genreIndex = genres.findIndex((g) => g.id === genre.id);
                        const headingId = 'genre-' + genre.id;
                        return (
                            <section key={genre.id} id={headingId} aria-labelledby={headingId + '-title'} className="scroll-mt-40 md:scroll-mt-48">
                                <header className="flex items-start gap-3 mb-4">
                                    <span className="w-11 h-11 shrink-0 rounded-xl bg-accent/10 border border-accent/20 flex items-center justify-center text-accent">
                                        <i className={'fas ' + genre.icon} aria-hidden="true"></i>
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="flex flex-wrap items-center gap-2">
                                            <span className="font-mono text-[11px] font-bold text-accent">{pad2(genreIndex + 1)}</span>
                                            <h2 id={headingId + '-title'} className="text-lg font-bold text-primary">{genre.name}</h2>
                                            <Chip>{genre.tools.length} tool{genre.tools.length === 1 ? '' : 's'}</Chip>
                                        </span>
                                        <span className="block text-sm text-secondary leading-relaxed mt-1">{genre.description}</span>
                                        <a
                                            href={BACKEND_URL + genre.endpoint}
                                            target="_blank"
                                            rel="noopener noreferrer"
                                            className="inline-block font-mono text-[11px] sm:text-xs text-accent bg-accent/10 border border-accent/20 rounded-md px-2 py-1 mt-2 break-all hover:underline"
                                        >
                                            {BACKEND_URL + genre.endpoint}
                                        </a>
                                    </span>
                                </header>

                                <div className="space-y-3 sm:space-y-4">
                                    {genre.tools.map((tool) => {
                                        const toolId = genre.id + ':' + tool.name;
                                        const open = normalizedQuery !== '' ? true : !collapsed.has(toolId);
                                        return (
                                            <ToolCard
                                                key={tool.name}
                                                tool={tool}
                                                genre={genre}
                                                open={open}
                                                onToggle={() => toggleTool(toolId)}
                                            />
                                        );
                                    })}
                                </div>
                            </section>
                        );
                    })}
                </div>
            )}

            <footer className="mt-8 border-t border-default pt-4 text-xs text-muted leading-relaxed">
                Notes: MCP tool prompts/descriptions are in English. Genre routes are mounted automatically from the server registry — a new genre only needs its own <span className="font-mono">genre_&lt;name&gt;.go</span> file, no manual routing.
            </footer>
        </div>
    );
}
