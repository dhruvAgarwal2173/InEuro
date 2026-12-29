import type { NextConfig } from "next";
import pkg from "./package.json";

const config: NextConfig = {
  output: "export",
  trailingSlash: true,
  images: { unoptimized: true },
  env: { NEXT_PUBLIC_APP_VERSION: pkg.version },
  // `./run.sh --lan` serves the site to phones on the Wi-Fi through one https address. While
  // developing, Next.js answers its own script requests only for origins named here.
  ...(process.env.LAN_HOST ? { allowedDevOrigins: [process.env.LAN_HOST] } : {}),
};

export default config;
