export type IconName =
  | 'business'
  | 'catalog'
  | 'receipt'
  | 'menu'
  | 'close'
  | 'search'
  | 'refresh'
  | 'arrow'
  | 'back'
  | 'shield'
  | 'logout';
const paths: Record<IconName, string> = {
  catalog: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
  receipt: 'M5 3h14v18l-4-2-3 2-3-2-4 2V3Zm3 4h8M8 11h8M8 15h5',
  business:
    'M4 21V5l8-2v18M12 9h8v12M2 21h20M7 7h2M7 11h2M7 15h2M7 19h2M15 13h2M15 17h2',
  menu: 'M4 6h16M4 12h16M4 18h16',
  close: 'm6 6 12 12M6 18 18 6',
  search: 'M21 21l-5-5M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0',
  refresh: 'M20 7V3m0 4h-4M20 7a9 9 0 1 0 1 8',
  arrow: 'M5 12h14m-6-6 6 6-6 6',
  back: 'M19 12H5m6-6-6 6 6 6',
  shield: 'M12 3 4 6v5c0 5 4 8 8 10 4-2 8-5 8-10V6l-8-3Zm-4 9 3 3 5-6',
  logout: 'M9 4H4v16h5M10 12h11m-5-5 5 5-5 5',
};
export function Icon({ name }: { name: IconName }) {
  return (
    <svg
      className="icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[name]} />
    </svg>
  );
}
