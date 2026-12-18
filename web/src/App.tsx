import { useEffect, useState } from "react";
import { type ApiStatus, checkHealth } from "./api";

const mensagens: Record<ApiStatus | "checando", string> = {
  checando: "Chamando a API...",
  ok: "API no ar.",
  fora: "A API não respondeu. Confira se ela está rodando e recarregue.",
};

export function App() {
  const [status, setStatus] = useState<ApiStatus | "checando">("checando");

  useEffect(() => {
    void checkHealth().then(setStatus);
  }, []);

  return (
    <main className="placa">
      <h1>board</h1>
      <p role="status">{mensagens[status]}</p>
    </main>
  );
}
