import type { NextConfig } from "next";
import pkg from "./package.json";

// The public site is served under a path of another site (docs/DEPLOY.md). deploy/build-site.sh sets
// this for that build only; unset, the site sits at "/" as it always has. lib/paths.ts reads the same value.
const basePath = (process.env.NEXT_PUBLIC_BASE_PATH || "").replace(/\/+$/, "");

const config: NextConfig = {
  output: "export",
  ...(basePath ? { basePath } : {}),
  trailingSlash: true,
  images: { unoptimized: true },
  env: { NEXT_PUBLIC_APP_VERSION: pkg.version },
  // `./run.sh --lan` serves the site to phones on the Wi-Fi through one https address. While
  // developing, Next.js answers its own script requests only for origins named here.
  ...(process.env.LAN_HOST ? { allowedDevOrigins: [process.env.LAN_HOST] } : {}),
};

export default config;
