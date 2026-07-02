import { createContext, createElement, useContext } from "react";
import type { ReactNode } from "react";
import type { Customer, IRLite } from "@monetakit/sdk";

export interface MonetaContextValue {
  catalog: IRLite;
  customer: Customer;
}

const MonetaContext = createContext<MonetaContextValue | null>(null);

export interface MonetaProviderProps {
  /** the compiled Planfile (planfile.lock.json) */
  catalog: IRLite;
  /** the current customer: which product they're on + their usage */
  customer: Customer;
  children?: ReactNode;
}

/** MonetaProvider supplies the compiled catalog + current customer to the hooks. */
export function MonetaProvider(props: MonetaProviderProps) {
  return createElement(
    MonetaContext.Provider,
    { value: { catalog: props.catalog, customer: props.customer } },
    props.children,
  );
}

export function useMoneta(): MonetaContextValue {
  const v = useContext(MonetaContext);
  if (!v) throw new Error("@monetakit/react: hooks must be used within <MonetaProvider>");
  return v;
}
