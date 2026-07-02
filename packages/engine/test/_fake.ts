// A fake D1 binding backed by Node's built-in SQLite (node:sqlite) — SQLite dialect
// with RETURNING, so d1Store's real SQL is exercised hermetically (no Cloudflare).
import { DatabaseSync } from "node:sqlite";
import { d1Store, migrate, type D1Like, type Store } from "../src/store.ts";

export function fakeD1(): D1Like {
  const db = new DatabaseSync(":memory:");
  return {
    prepare(sql: string) {
      return {
        bind(...params: unknown[]) {
          return {
            async all() {
              const stmt = db.prepare(sql);
              if (/returning/i.test(sql) || /^\s*select/i.test(sql)) {
                return { results: stmt.all(...(params as any[])) as any[] };
              }
              stmt.run(...(params as any[]));
              return { results: [] };
            },
          };
        },
      };
    },
  };
}

export async function freshStore(): Promise<Store> {
  const d1 = fakeD1();
  await migrate(d1);
  return d1Store(d1);
}

export const seatsLines = [{ key: "seats", price: { amount: 800 }, quantity: 10 }]; // -> 8000
