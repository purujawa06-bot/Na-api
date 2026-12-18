import React from 'react';
import Script from 'next/script';
import './globals.css';
import Navbar from '../components/Navbar';
import BottomNav from '../components/BottomNav';
import NextNProgress from '../components/NextNProgress';
import Footer from '../components/Footer';
import FeaturedPopup from '../components/FeaturedPopup';
import SupportMePopup from '../components/SupportMePopup';
import JsonLd from '../components/JsonLd';

export const viewport = {
  width: 'device-width',
  initialScale: 1,
  maximumScale: 1,
  userScalable: false,
  interactiveWidget: 'resizes-content',
};

export const metadata = {
  metadataBase: new URL('http://na-api.puruboy.duckdns.org'),
  title: {
    default: 'PURU TOOLS MCP - Platform MCP Tools untuk Developer Indonesia',
    template: '%s | Puru Tools MCP'
  },
  description: 'Puru Tools MCP adalah platform MCP tools untuk developer Indonesia. Menyediakan layanan AI, downloader, tools, dan utilitas yang dapat diakses lewat endpoint MCP.',
  keywords: ['Puru Tools MCP', 'MCP Server', 'MCP Tools', 'API Indonesia', 'Developer Tools', 'PuruBoy', 'Model Context Protocol'],
  authors: [{ name: 'PuruBoy', url: 'https://github.com/purujawa06-bot' }],
  creator: 'PuruBoy',
  publisher: 'Puru Tools MCP',
  alternates: {
    canonical: 'http://na-api.puruboy.duckdns.org',
  },
  openGraph: {
    title: 'PURU TOOLS MCP - Platform MCP Tools',
    description: 'Akses ratusan endpoint API gratis untuk AI, Downloader, Anime, dan Tools. Dokumentasi lengkap, respons cepat, dan gratis untuk semua developer Indonesia.',
    url: 'http://na-api.puruboy.duckdns.org',
    siteName: 'Puru Tools MCP',
    locale: 'id_ID',
    type: 'website',
    images: [
      {
        url: 'https://raw.githubusercontent.com/purujawa06-bot/Na-media/main/puruboy-ch.jpg',
        width: 1280,
        height: 1253,
        alt: 'Puru Tools MCP',
      },
    ],
  },
  twitter: {
    card: 'summary_large_image',
    title: 'PURU TOOLS MCP - Platform MCP Tools',
    description: 'Platform REST API gratis untuk developer Indonesia dengan fitur AI, Downloader, Anime, dan Tools.',
    creator: '@puruboy',
    images: ['https://raw.githubusercontent.com/purujawa06-bot/Na-media/main/puruboy-ch.jpg'],
  },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      'max-video-preview': -1,
      'max-image-preview': 'large',
      'max-snippet': -1,
    },
  },
  icons: {
    icon: [
      { url: '/favicon.jpg', type: 'image/jpeg' },
      { url: '/favicon.ico', sizes: 'any' },
    ],
    apple: '/favicon.jpg',
  },
  verification: {
    google: 'google41f3f05fef8cd977',
  },
  category: 'technology',
  manifest: '/manifest.json',
};

export default function RootLayout({ children }) {
  return (
    <html lang="id">
      <body className="antialiased pb-24">
        <JsonLd />
        <Script 
          src="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.9.0/highlight.min.js" 
          strategy="afterInteractive" 
        />
        
        <NextNProgress />
        <FeaturedPopup />
        <SupportMePopup />
        <Navbar />
        
        <div className="background-animation"></div>
        
        {/* Menggunakan min-h-dvh untuk stabilitas viewport pada mobile */}
        <div className="container mx-auto px-4 max-w-md md:max-w-3xl min-h-dvh relative z-10 pt-6 md:pt-24">
            <main className="relative z-20">{children}</main>
            <Footer />
        </div>
        <BottomNav />
      </body>
    </html>
  );
}
