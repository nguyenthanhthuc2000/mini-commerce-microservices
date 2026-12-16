import type { ReactNode } from 'react';

import { useCategories } from './hooks';

// The catalog has no photos: each category gets a drawing. Colors come from index.css.
const drawings: Record<string, ReactNode> = {
  phones: (
    <>
      <rect className="art-ink" x="38" y="14" width="44" height="92" rx="9" />
      <rect className="art-accent" x="42" y="18" width="36" height="84" rx="5" />
      <circle className="art-sun" cx="60" cy="72" r="13" />
      <rect className="art-ink" x="53" y="22" width="14" height="4" rx="2" />
    </>
  ),
  audio: (
    <>
      <path className="art-line" d="M27 72V60a33 33 0 0 1 66 0v12" />
      <rect className="art-accent" x="19" y="62" width="20" height="36" rx="9" />
      <rect className="art-accent" x="81" y="62" width="20" height="36" rx="9" />
      <rect className="art-sun" x="35" y="66" width="7" height="28" rx="3.5" />
      <rect className="art-sun" x="78" y="66" width="7" height="28" rx="3.5" />
    </>
  ),
  laptops: (
    <>
      <rect className="art-ink" x="24" y="28" width="72" height="52" rx="5" />
      <rect className="art-accent" x="28" y="32" width="64" height="44" rx="2" />
      <path className="art-sun" d="M28 76l22-24 15 15 9-8 18 17z" />
      <path className="art-ink" d="M12 82h96v3a7 7 0 0 1-7 7H19a7 7 0 0 1-7-7z" />
    </>
  ),
  accessories: (
    <>
      <path className="art-line" d="M60 84v8a12 12 0 0 0 24 0V40a12 12 0 0 1 24 0v14" />
      <path className="art-ink" d="M45 16h7v20h-7zM68 16h7v20h-7z" />
      <rect className="art-accent" x="34" y="32" width="52" height="54" rx="9" />
      <path className="art-sun" d="M63 42L47 62h11l-3 14 17-21H61z" />
    </>
  ),
};

const box = (
  <>
    <path className="art-accent" d="M60 18l40 20v44l-40 20-40-20V38z" />
    <path className="art-ink" d="M60 58l40-20v44l-40 20z" />
    <path className="art-sun" d="M36 30l40 20v12l8-4V46L44 26z" />
  </>
);

export function CategoryArt({ slug }: { slug: string | undefined }) {
  return (
    <svg className="art" viewBox="0 0 120 120" aria-hidden="true" focusable="false">
      {drawings[slug ?? ''] ?? box}
    </svg>
  );
}

export function ProductArt({ categoryId }: { categoryId: number | undefined }) {
  const categories = useCategories();
  return (
    <CategoryArt slug={categories.data?.find((category) => category.id === categoryId)?.slug} />
  );
}
