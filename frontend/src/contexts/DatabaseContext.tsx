import {
  createContext,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { getDatabaseVersion, refreshDatabase } from "../helpers/api";
import useToken from "../hooks/useToken";
import { toast } from "react-toastify";
import useGlobalLoading from "../hooks/useGlobalLoading";
import { getLocalDatabase, saveDatabaseToOPFS } from "../helpers/database";
import initSqlJs, { type Database } from "sql.js";

const DB_VERSION_KEY = "PRESENSEE_DB_VERSION";

export function DatabaseContextConsumer({ children }: { children: any }) {
  const [db, setDb] = useState<Database>();
  const [token] = useToken();
  const [refreshDb, setRefreshDb] = useState(0);
  const [, setIsLoading] = useGlobalLoading();

  const config = {
    locateFile: (filename: string) => `/${filename}`,
  };

  const loaded = useRef(false);

  useEffect(() => {
    if (!token) return;
    if (loaded.current) return;

    loaded.current = true;

    initSqlJs(config).then(async (SQL) => {
      setIsLoading(true);
      try {
        const { exists, db: localDb } = await getLocalDatabase();

        let remoteVersion = "";
        try {
          remoteVersion = await getDatabaseVersion(token);
        } catch {
          remoteVersion = "";
        }

        const localVersion = localStorage.getItem(DB_VERSION_KEY) || "";
        const needRefresh =
          !exists ||
          (remoteVersion !== "" && localVersion !== remoteVersion);

        if (needRefresh) {
          const sql = await refreshDatabase(token);
          const freshDb = new SQL.Database();
          freshDb.run(sql);
          if (
            typeof navigator !== "undefined" &&
            navigator.storage &&
            typeof navigator.storage.getDirectory === "function"
          ) {
            saveDatabaseToOPFS(freshDb).catch(() => {});
          }
          if (remoteVersion !== "") {
            localStorage.setItem(DB_VERSION_KEY, remoteVersion);
          }
          setDb(freshDb);
        } else {
          setDb(localDb);
        }
      } catch {
        toast.error(
          "Gagal mendapatkan database, coba periksa koneksi internet atau mungkin PC server sedang mati"
        );
      } finally {
        setTimeout(() => {
          setIsLoading(false);
        }, 500);
      }
    });
  }, [token, refreshDb]);

  return (
    <DatabaseContext value={[db, refreshDb, setRefreshDb]}>
      {children}
    </DatabaseContext>
  );
}

type DatabaseContextProps = [
  Database | undefined,
  number | null,
  Dispatch<SetStateAction<number>> | null,
];

const DatabaseContext = createContext<DatabaseContextProps>([
  undefined,
  null,
  null,
]);

export default DatabaseContext;
