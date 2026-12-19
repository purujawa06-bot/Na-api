
'use client';
import React from 'react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';

const BottomNav = () => {
    const [isOpen, setIsOpen] = React.useState(false);
    const pathname = usePathname();

    const navLinks = [
        { name: 'Home', href: '/', icon: 'fa-home' },
        { name: 'Docs', href: '/docs', icon: 'fa-book-open' },
        { name: 'Chat', href: '/chat', icon: 'fa-comments' },
        { name: 'Blog', href: '/blog', icon: 'fa-newspaper' },
        { name: 'Scripts', href: '/userscripts', icon: 'fa-cubes' },
    ];

    const normalizedPath = (pathname || '').replace(/\/+$/, '') || '/';
    if (normalizedPath === '/chat' || normalizedPath.startsWith('/chat/')) return null;
    const isDocs = normalizedPath === '/docs' || normalizedPath.startsWith('/docs/');

    return (
        <>
            {/* Bottom Bar */}
            <nav className={`fixed bottom-0 left-0 right-0 h-20 border-t backdrop-blur-lg z-50 md:hidden flex items-center justify-center shadow-2xl shadow-black ${isDocs ? 'bg-[#3f2f25]/95 border-[#664f3e]' : 'bg-card/80 border-default'}`}>
                <button
                    onClick={() => setIsOpen(!isOpen)}
                    className={`w-14 h-14 rounded-full flex items-center justify-center shadow-lg active:scale-90 transition-all duration-300 ${isDocs ? 'bg-[#f4c48c] text-[#2b1e17] shadow-[0_10px_25px_rgba(244,196,140,0.35)]' : 'bg-purple-600 text-white shadow-purple-600/40'}`}
                >
                    <i className={`fas ${isOpen ? 'fa-times' : 'fa-bars'} text-xl`}></i>
                </button>
            </nav>

            {/* Bottom Sheet Menu */}
            <div className={`fixed inset-x-0 bottom-0 z-[60] border-t transition-transform duration-500 ease-in-out transform ${isOpen ? 'translate-y-0' : 'translate-y-full'} md:hidden rounded-t-[2.5rem] shadow-2xl ${isDocs ? 'bg-[#3f2f25] border-[#664f3e]' : 'bg-card border-default'}`}>
                <div className="p-6 flex flex-col gap-4">
                    <div className={`w-12 h-1.5 rounded-full mx-auto mb-6 ${isDocs ? 'bg-[#7a5f4a]' : 'bg-default'}`}></div>
                    
                    <div className="grid grid-cols-2 gap-3">
                        {navLinks.map((link) => {
                            const isActive = link.href === '/' ? pathname === '/' : pathname.startsWith(link.href);
                            return (
                                <Link
                                    key={link.href}
                                    href={link.href}
                                    onClick={() => setIsOpen(false)}
                                    className={`flex items-center gap-3 p-4 rounded-2xl transition-all duration-300 ${isActive ? (isDocs ? 'bg-[#f4c48c] text-[#2b1e17] shadow-lg' : 'bg-purple-500 text-white shadow-lg shadow-purple-500/30') : (isDocs ? 'bg-[#4a372b] text-[#d9c4ae] hover:text-[#fff5e9]' : 'bg-default text-muted hover:text-white')}`}
                                >
                                    <i className={`fas ${link.icon} w-5 text-center`}></i>
                                    <span className="font-bold text-sm">{link.name}</span>
                                </Link>
                            );
                        })}
                    </div>
                </div>
            </div>

            {/* Overlay */}
            {isOpen && (
                <div
                    className="fixed inset-0 bg-black/60 backdrop-blur-sm z-[55] md:hidden"
                    onClick={() => setIsOpen(false)}
                ></div>
            )}
        </>
    );
};

export default BottomNav;