import { useEffect, useState } from 'react';

const GLYPHS = '0123456789ABCDEF#-%*';

interface DecryptedTextProps {
  text: string;
  className?: string;
  speedMs?: number;
}

/**
 * React Bits-inspired DecryptedText reveal for invite codes, IPs and statuses.
 */
export function DecryptedText({ text, className = '', speedMs = 24 }: DecryptedTextProps) {
  const [display, setDisplay] = useState(text);

  useEffect(() => {
    const prefersReduced =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced || !text) {
      setDisplay(text);
      return;
    }

    let step = 0;
    const total = text.length;
    const id = window.setInterval(() => {
      step += 0.65;
      const revealed = Math.floor(step);
      let out = '';
      for (let i = 0; i < total; i++) {
        const ch = text[i];
        if (ch === ' ' || ch === '-' || ch === '.' || ch === ':' || ch === '#') {
          out += ch;
        } else if (i < revealed) {
          out += ch;
        } else {
          out += GLYPHS[Math.floor(Math.random() * GLYPHS.length)];
        }
      }
      setDisplay(out);
      if (revealed >= total) {
        setDisplay(text);
        window.clearInterval(id);
      }
    }, speedMs);

    return () => window.clearInterval(id);
  }, [text, speedMs]);

  return <span className={className}>{display}</span>;
}
