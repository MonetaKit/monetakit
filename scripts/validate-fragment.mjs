// Validate a JSON fragment against a $def of schema/ir.schema.json
// usage: node scripts/validate-fragment.mjs <DefName> '<json>'
import Ajv2020 from "ajv/dist/2020.js";
import addFormats from "ajv-formats";
import { readFileSync } from "node:fs";

const schema = JSON.parse(readFileSync(new URL("../schema/ir.schema.json", import.meta.url)));
const ajv = new Ajv2020({ allErrors: true, strict: false });
addFormats(ajv);
ajv.addSchema(schema);

const def = process.argv[2];
const data = JSON.parse(process.argv[3]);
const ref = schema.$id + "#/$defs/" + def;
const validate = ajv.getSchema(ref);
if (!validate) { console.error("no such def:", def); process.exit(2); }
const ok = validate(data);
console.log(JSON.stringify({ def, ok, errors: validate.errors || null }));
