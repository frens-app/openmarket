import { defineRailway, project, service, preserve } from "railway/iac";

// Own only this experiment. The API and database remain outside this partial.
export const partial = "openmarket-mcp";

export default defineRailway(() => project("openmarket", {
  resources: [service("mcp", {
    healthcheck: "/health",
    healthcheckTimeout: 30,
    replicas: 1,
    env: { MCP_API_KEY: preserve(), FACEBOOK_PROXY_URL: preserve() },
    build: { builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    deploy: { restartPolicyType: "ON_FAILURE", restartPolicyMaxRetries: 3 },
  })],
}));
