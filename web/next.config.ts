import type { NextConfig } from "next";

const apiOrigin = process.env.TIMELAPSE_API_ORIGIN ?? "http://127.0.0.1:8080";

const config: NextConfig = {
  poweredByHeader: false,
  devIndicators: false,
  async rewrites() {
    return [{ source: "/api/:path*", destination: apiOrigin + "/:path*" }];
  },
};

export default config;
