// Writes the `_headers` file into the prepared site folder: node scripts/write-headers.mjs <folder> [base path]
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { headersFile, DEFAULT_BASE } from "../src/routing.js";

const [dir, base = DEFAULT_BASE] = process.argv.slice(2);
if (!dir) {
  console.error("usage: node scripts/write-headers.mjs <site folder> [base path]");
  process.exit(2);
}
writeFileSync(join(dir, "_headers"), headersFile(base));
