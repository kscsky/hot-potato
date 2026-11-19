import path from "node:path";
import type { NextConfig } from "next";

const buildCpus = Number(process.env.HP_BUILD_CPUS ?? 2);

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  agentRules: false,
  devIndicators: false,
  output: "standalone",
  outputFileTracingRoot: path.join(__dirname, "../.."),
  experimental: {
    cpus: buildCpus,
  },
  env: {
    NEXT_PUBLIC_HP_API_BASE_URL:
      process.env.HP_API_BASE_URL ?? "http://localhost:8080",
  },
};

export default nextConfig;
