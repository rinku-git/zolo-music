import { defineRailway, github, postgres, project, redis, service } from "railway/iac";

// Infraestructura del proyecto zolo en Railway.
// Las variables de entorno se gestionan en el dashboard (variables: unmanaged).
//
// Variables a definir en el dashboard:
//   musicapp-worker: MUSICAPP_DATABASE_URL (referencia a Postgres.DATABASE_URL)
//   musicapp-api:    MUSICAPP_REDIS_URL (referencia a Redis.REDIS_URL)
//   ambos:           MUSICAPP_METRICS_TOKEN
export default defineRailway(() => {
  const Postgres = postgres("Postgres", { region: "iad", volume: { alerts: { usage: { "100": {}, "80": {}, "95": {} } }, allowOnlineResize: true, region: "iad", sizeMB: 500 } });
  Postgres.deploy = { multiRegionConfig: { iad: { numReplicas: 1 } } };
  Postgres.networking = { privateNetworkEndpoint: "postgres", tcpProxies: { "5432": {} } };

  const Redis = redis("Redis", { region: "iad", volume: { alerts: { usage: { "100": {}, "80": {}, "95": {} } }, allowOnlineResize: true, region: "iad", sizeMB: 500 } });
  Redis.deploy = { multiRegionConfig: { iad: { numReplicas: 1 } } };
  Redis.networking = { privateNetworkEndpoint: "redis" };

  const musicappApi = service("musicapp-api", {
    source: github("rinku-git/zolo-music", { branch: "main", checkSuites: false }),
    build: { buildEnvironment: "V3", builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    start: "/app/api",
    preDeploy: "/app/admin migrate up",
    healthcheck: "/readyz",
    healthcheckTimeout: 120,
    replicas: { "iad": 1 },
  });

  // Una sola réplica: reconcile, particiones y retención son idempotentes, pero
  // conviene evitar carreras entre workers. El worker escucha /healthz y
  // /metrics en MUSICAPP_WORKER_METRICS_ADDR (por defecto respeta PORT).
  const musicappWorker = service("musicapp-worker", {
    source: github("rinku-git/zolo-music", { branch: "main", checkSuites: false }),
    build: { buildEnvironment: "V3", builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    start: "/app/worker",
    healthcheck: "/healthz",
    healthcheckTimeout: 120,
    replicas: { "iad": 1 },
  });

  return project("zolo", {
    variables: { managed: false },
    resources: [musicappApi, musicappWorker, Postgres, Redis],
  });
});
