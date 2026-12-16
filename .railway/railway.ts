import { defineRailway, github, postgres, project, service } from "railway/iac";

// Infraestructura del proyecto zolo en Railway.
// Las variables de entorno se gestionan en el dashboard (variables: unmanaged).
export default defineRailway(() => {
  const Postgres = postgres("Postgres", { region: "iad", volume: { alerts: { usage: { "100": {}, "80": {}, "95": {} } }, allowOnlineResize: true, region: "iad", sizeMB: 500 } });
  Postgres.deploy = { multiRegionConfig: { iad: { numReplicas: 1 } } };
  Postgres.networking = { privateNetworkEndpoint: "postgres", tcpProxies: { "5432": {} } };
  const musicappApi = service("musicapp-api", {
    source: github("rinku-git/zolo-music", { branch: "main", checkSuites: false }),
    build: { buildEnvironment: "V3", builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    start: "/app/api",
    preDeploy: "/app/admin migrate up",
    healthcheck: "/readyz",
    healthcheckTimeout: 120,
    replicas: { "iad": 1 },
  });

  return project("zolo", {
    variables: { managed: false },
    resources: [musicappApi, Postgres],
  });
});
