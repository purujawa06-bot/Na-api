import React from 'react';

export const metadata = {
    title: 'MCP Docs | Puru Tools MCP',
    description: 'Documentation for Puru Tools MCP server and available tools.',
};

const tools = [
    {
        name: 'web_fetch',
        description: 'Fetch content from a URL. Returns paged content as text, raw HTML, or base64 file data.',
        parameters: [
            { name: 'url', type: 'string', required: true, description: 'The HTTP or HTTPS URL to fetch.' },
            { name: 'start_line', type: 'integer', required: false, description: '1-based line number to start reading from. Default: 1.' },
            { name: 'length', type: 'integer', required: false, description: 'Maximum number of lines to return. Default: 200. Max: 2000.' },
            { name: 'response_type', type: 'string', required: false, description: 'Response format: text, html, or file. Default: text.' },
        ],
        example: {
            url: 'https://example.com',
            start_line: 1,
            length: 50,
            response_type: 'text',
        },
    },
];

function Badge({ children, tone = 'accent' }) {
    const toneClass = tone === 'green'
        ? 'bg-emerald-500/10 text-emerald-300 border-emerald-500/20'
        : 'bg-accent/10 text-accent border-accent/20';
    return (
        <span className={`inline-flex items-center px-2 py-0.5 rounded-md text-[10px] font-bold uppercase tracking-wider border ${toneClass}`}>
            {children}
        </span>
    );
}

export default function DocsPage() {
    const endpoint = '/mcp';

    return (
        <div className="pb-6 animate-fade-in">
            <div className="mb-8 pt-2">
                <div className="flex items-center gap-2 mb-3">
                    <Badge>MCP Server</Badge>
                    <Badge tone="green">v0.1.0</Badge>
                </div>
                <h1 className="text-3xl font-extrabold text-primary tracking-tight mb-2">Puru Tools MCP</h1>
                <p className="text-secondary text-sm leading-relaxed max-w-2xl">
                    MCP server documentation. Connect your MCP client to the endpoint below and use the available tools.
                </p>
            </div>

            <div className="native-card p-5 mb-4">
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-2">Endpoint</div>
                <div className="flex flex-col gap-2">
                    <code className="text-sm text-primary bg-input/60 border border-default rounded-xl px-3 py-2 break-all">
                        {endpoint}
                    </code>
                    <p className="text-xs text-secondary">
                        Transport: <span className="text-primary font-medium">Streamable HTTP</span>. Use this URL as the MCP server endpoint in your client.
                    </p>
                </div>
            </div>

            <div className="native-card p-5 mb-6">
                <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-3">Quick Connect</div>
                <pre className="text-xs text-gray-300 bg-black/30 border border-default rounded-xl p-4 overflow-x-auto leading-relaxed">
{`{
  "mcpServers": {
    "puru-tools-mcp": {
      "url": "https://<your-backend-host>/mcp"
    }
  }
}`}
                </pre>
            </div>

            <div className="flex items-center justify-between mb-3">
                <h2 className="text-lg font-bold text-primary">Tools</h2>
                <span className="text-xs text-muted">{tools.length} tool</span>
            </div>

            <div className="space-y-4">
                {tools.map((tool) => (
                    <div key={tool.name} className="native-card p-5">
                        <div className="flex items-start justify-between gap-3 mb-3">
                            <div>
                                <h3 className="text-base font-bold text-primary font-mono">{tool.name}</h3>
                                <p className="text-sm text-secondary mt-1 leading-relaxed">{tool.description}</p>
                            </div>
                            <Badge>Tool</Badge>
                        </div>

                        <div className="mb-4">
                            <div className="text-[11px] font-bold text-muted uppercase tracking-widest mb-2">Parameters</div>
                            <div className="overflow-x-auto">
                                <table className="w-full text-sm border-collapse">
                                    <thead>
                                        <tr className="text-left text-[11px] uppercase tracking-wider text-muted border-b border-default">
                                            <th className="py-2 pr-3 font-bold">Name</th>
                                            <th className="py-2 pr-3 font-bold">Type</th>
                                            <th className="py-2 pr-3 font-bold">Required</th>
                                            <th className="py-2 font-bold">Description</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {tool.parameters.map((param) => (
                                            <tr key={param.name} className="border-b border-default/60 last:border-b-0 align-top">
                                                <td className="py-2.5 pr-3 font-mono text-accent text-xs">{param.name}</td>
                                                <td className="py-2.5 pr-3 text-secondary text-xs">{param.type}</td>
                                                <td className="py-2.5 pr-3 text-xs">
                                                    {param.required
                                                        ? <span className="text-amber-300 font-semibold">yes</span>
                                                        : <span className="text-muted">no</span>}
                                                </td>
                                                <td className="py-2.5 text-secondary text-xs leading-relaxed">{param.description}</td>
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
                    </div>
                ))}
            </div>

            <div className="mt-6 text-xs text-muted leading-relaxed">
                Notes: MCP tool prompts/descriptions are in English. More tools will be added under grouped MCP endpoints.
            </div>
        </div>
    );
}
