import { Link, Route, Routes } from 'react-router-dom';

export function App() {
  return (
    <>
      <a className="skip-link" href="#main">
        Lewati ke konten
      </a>
      <header>
        <Link to="/" aria-label="Pengepul beranda">
          Pengepul
        </Link>
        <span>Admin platform</span>
      </header>
      <main id="main">
        <Routes>
          <Route
            path="/"
            element={
              <>
                <h1>Pengepul Admin</h1>
                <p>Ruang kerja admin sedang disiapkan.</p>
              </>
            }
          />
          <Route
            path="*"
            element={
              <>
                <h1>Halaman tidak ditemukan</h1>
                <Link to="/">Kembali ke beranda</Link>
              </>
            }
          />
        </Routes>
      </main>
    </>
  );
}
