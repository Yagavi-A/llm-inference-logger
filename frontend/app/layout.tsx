import type { Metadata } from "next";
import Link from "next/link";
import "./globals.css";

export const metadata: Metadata = {
  title: "LLM Inference Logger",
  description: "Multi-turn chat with inference logging",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <nav className="topNav">
          <Link href="/">Chat</Link>
          <Link href="/logs">Inference Logs</Link>
        </nav>
        {children}
      </body>
    </html>
  );
}
