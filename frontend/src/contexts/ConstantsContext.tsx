import { createContext, type JSX } from "react";

type ConstantsProps = {
  AUTHOR_NAME: string;
  AUTHOR_SITE: string;
  WELCOME_MESSAGE: string;
  GITHUB_URL: string;
};

const CONSTANTS: ConstantsProps = {
  AUTHOR_NAME: "Salis Mazaya",
  AUTHOR_SITE: "https://mazaya.is-a.dev",
  GITHUB_URL: "https://github.com/salismazaya/presensee-performance",
  WELCOME_MESSAGE:
    "Presensee adalah aplikasi absensi siswa untuk sekolah dengan arsitektur offline-first. Absensi tetap dapat diisi saat koneksi terputus, lalu disinkronkan ketika perangkat kembali online.\n\nIni adalah versi Go dari Presensee. Frontend React tetap dipakai, sedangkan backend Django diganti Go Fiber dan SQLite, sehingga aplikasi dapat dijalankan dari satu binary tanpa Redis atau server database tambahan.\n\nKode sumber tersedia di https://github.com/salismazaya/presensee-performance",
};

export function ConstantsContextConsumer({
  children,
}: {
  children: JSX.Element;
}) {
  return <ConstantsContext value={CONSTANTS}>{children}</ConstantsContext>;
}

const ConstantsContext = createContext<ConstantsProps>(CONSTANTS);

export default ConstantsContext;
