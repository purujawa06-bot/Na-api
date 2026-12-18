import React from 'react';

export const metadata = {
    title: 'MCP Docs | Puru Tools MCP',
    description: 'Documentation for Puru Tools MCP server and available tools by genre/category.',
};

const BACKEND_URL = 'https://na-api-nue-api-e7bfd3f4.koyeb.app';
const MCP_URL = BACKEND_URL + '/mcp';
const WEB_MCP_URL = BACKEND_URL + '/mcp/web';

// Genre = tool category. Add new tools under the matching genre,
// or create a new genre when a group of tools shares an endpoint.
const genres = [
    {
        id: 'web',
        name: 'Web',
        icon: 'fa-globe',
        endpoint: '/mcp/web',
        description: 'Fetch and read content from the public web.',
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
            },
        ],
    },
];

const totalTools = genres.reduce((sum, genre) => sum + genre.tools.length, 0);

function Badge({ children, tone = 'accent' }) {
    const toneClass = tone === 'green'
        ? 'bg-emerald-500/10 text-emerald-300 border-emerald-500/20'
        : tone === 'muted'
            ? 'bg-white/5 text-secondary border-default'
            : 'bg-accent/10 text-accent border-accent/20';
    return (
        <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[10px] font-bold uppercase tracking-wider border ${toneClass}`}>
            {children}
        </span>
    );
}

function ToolCard({ tool }) {
    return (
        <article className="native-card p-5">
            <div className="flex items-start justify-between gap-3 mb-3">
                <div className="min-w-0">
                    <h3 className="text-base font-bold text-primary font-mono break-all">{tool.name}</h3>
                    <p className="text-sm text-secondary mt-1 leading-relaxed">{tool.description}</p>
                </div>
                <Badge>Tool</Badge>
            </div>

            <div className="mb-4">
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-2">Parameters</div>
                <div className="overflow-x-auto rounded-xl border border-default">
                    <table className="w-full text-sm border-collapse min-w-[520px]">
                        <thead>
                            <tr className="text-left text-[11px] uppercase tracking-wider text-muted bg-white/[0.02]">
                                <th className="px-3 py-2 font-bold">Name</th>
                                <th className="px-3 py-2 font-bold">Type</th>
                                <th className="px-3 py-2 font-bold">Required</th>
                                <th className="px-3 py-2 font-bold">Description</th>
                            </tr>
                        </thead>
                        <tbody>
                            {tool.parameters.map((param) => (
                                <tr key={param.name} className="border-t border-default/60 align-top">
                                    <td className="px-3 py-2.5 font-mono text-accent text-xs whitespace-nowrap">{param.name}</td>
                                    <td className="px-3 py-2.5 text-secondary text-xs whitespace-nowrap">{param.type}</td>
                                    <td className="px-3 py-2.5 text-xs whitespace-nowrap">
                                        {param.required
                                            ? <span className="text-amber-300 font-semibold">yes</span>
                                            : <span className="text-muted">no</span>}
                                    </td>
                                    <td className="px-3 py-2.5 text-secondary text-xs leading-relaxed">{param.description}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            </div>

            <div>
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-2">Example Input</div>
                <pre className="text-xs text-gray-300 bg-black/30 border border-default rounded-xl p-4 overflow-x-auto leading-relaxed">
                    {JSON.stringify(tool.example, null, 2)}
                </pre>
            </div>
        </article>
    );
}

export default function DocsPage() {
    return (
        <div className="pb-6 animate-fade-in">
            {/* Header */}
            <div className="mb-6 pt-2">
                <div className="flex flex-wrap items-center gap-2 mb-3">
                    <Badge>MCP Server</Badge>
                    <Badge tone="green">v0.1.0</Badge>
                    <Badge tone="muted">{totalTools} tool{totalTools === 1 ? '' : 's'}</Badge>
                    <Badge tone="muted">{genres.length} genre{genres.length === 1 ? '' : 's'}</Badge>
                </div>
                <h1 className="text-3xl font-extrabold text-primary tracking-tight mb-2">Puru Tools MCP</h1>
                <p className="text-secondary text-sm leading-relaxed max-w-2xl">
                    MCP server documentation, organized by genre. Connect your MCP client to the endpoint below and use the available tools.
                </p>
            </div>

            {/* Endpoint */}
            <section className="native-card p-5 mb-4">
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-2">MCP Endpoint</div>
                <a
                    href={MCP_URL}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="block font-mono text-sm text-accent bg-input/60 border border-default rounded-xl px-3 py-3 break-all hover:border-accent/40 transition-colors"
                >
                    {MCP_URL}
                </a>
                <div className="flex flex-wrap gap-x-4 gap-y-1 mt-3 text-xs text-secondary">
                    <span>Transport: <span className="text-primary font-medium">Streamable HTTP</span></span>
                    <span>Backend: <a className="text-accent hover:underline break-all" href={BACKEND_URL} target="_blank" rel="noopener noreferrer">{BACKEND_URL}</a></span>
                    <span>Health: <a className="text-accent hover:underline" href={`${BACKEND_URL}/healthz`} target="_blank" rel="noopener noreferrer">/healthz</a></span>
                    <span>Web genre: <a className="text-accent hover:underline break-all" href={WEB_MCP_URL} target="_blank" rel="noopener noreferrer">{WEB_MCP_URL}</a></span>
                </div>
            </section>

            {/* Quick connect */}
            <section className="native-card p-5 mb-6">
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-3">Quick Connect</div>
                <pre className="text-xs text-gray-300 bg-black/30 border border-default rounded-xl p-4 overflow-x-auto leading-relaxed">
{`{
  "mcpServers": {
    "puru-tools-mcp": {
      "url": "${MCP_URL}"
    }
  }
}`}
                </pre>
            </section>

            {/* Genre index */}
            <div className="flex items-center justify-between mb-3">
                <h2 className="text-lg font-bold text-primary">Genres</h2>
                <span className="text-xs text-muted">{genres.length} genre</span>
            </div>

            <nav className="grid grid-cols-1 sm:grid-cols-2 gap-3 mb-8" aria-label="Tool genres">
                {genres.map((genre) => (
                    <a
                        key={genre.id}
                        href={`#genre-${genre.id}`}
                        className="native-card p-4 flex items-center gap-3 hover:border-accent/40 transition-colors group"
                    >
                        <div className="w-10 h-10 shrink-0 rounded-xl bg-accent/10 border border-accent/20 flex items-center justify-center text-accent group-hover:scale-105 transition-transform">
                            <i className={`fas ${genre.icon}`} aria-hidden="true"></i>
                        </div>
                        <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2 flex-wrap">
                                <span className="text-sm font-bold text-primary">{genre.name}</span>
                                <Badge tone="muted">{genre.tools.length} tool{genre.tools.length === 1 ? '' : 's'}</Badge>
                            </div>
                            <div className="text-[11px] text-muted font-mono truncate">{genre.endpoint}</div>
                        </div>
                        <i className="fas fa-chevron-right text-[10px] text-muted" aria-hidden="true"></i>
                    </a>
                ))}
            </nav>

            {/* Genre sections */}
            <div className="space-y-10">
                {genres.map((genre) => (
                    <section key={genre.id} id={`genre-${genre.id}`} className="scroll-mt-6">
                        <div className="flex flex-wrap items-end justify-between gap-2 mb-1">
                            <h2 className="text-lg font-bold text-primary flex items-center gap-2">
                                <i className={`fas ${genre.icon} text-accent text-sm`} aria-hidden="true"></i>
                                {genre.name}
                            </h2>
                            <code className="text-[11px] font-mono text-accent bg-accent/10 border border-accent/20 rounded-md px-2 py-0.5">
                                {BACKEND_URL}{genre.endpoint}
                            </code>
                        </div>
                        <p className="text-sm text-secondary mb-4 leading-relaxed">{genre.description}</p>

                        <div className="space-y-4">
                            {genre.tools.map((tool) => (
                                <ToolCard key={tool.name} tool={tool} />
                            ))}
                        </div>
                    </section>
                ))}
            </div>

            <div className="mt-8 text-xs text-muted leading-relaxed">
                Notes: MCP tool prompts/descriptions are in English. Genre routes are mounted automatically from the server registry — a new genre only needs its own <span className="font-mono">genre_&lt;name&gt;.go</span> file, no manual routing.
            </div>
        </div>
    );
}
