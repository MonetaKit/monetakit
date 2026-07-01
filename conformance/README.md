# Conformance vectors

Language-neutral test vectors that every implementation must satisfy, so behavior
agrees bit-for-bit across languages and adapters.

- **`entitlements/`** — `check(plan, customer, feature) → CheckResult`. The reference
  TS SDK (`@monetakit/sdk`) and every generated SDK (Go/Ruby/PHP/Python/…) run these.
- **`adapters/`** *(planned)* — scenarios each PSP adapter must pass via the
  `adapterkit` conformance harness.

Vectors are plain JSON so any language can load them. Adding a behavior means adding
a vector here first.
