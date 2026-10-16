# Relay testing console

Start the services from the repository root:

```powershell
docker compose --env-file deploy/.env.example -f deploy/docker-compose.yml up -d --build
```

From `web`, run `npm ci` and `npm run dev`, then open http://localhost:5173. The development proxy forwards coordinator requests to port 8080 and receipt queries to port 8090.

Submit a goal or choose one of the latest 100 runs. Each run has a shareable hash URL. Select a task in the tree to inspect its result, worker, and attempt. The Events and Side effects tabs show the latest 200 records of each kind. Receipts come directly from the notifier and last for its process lifetime.

The console polls live services. With a blank model key, workers return their scripted answer. A dead root exposes the replay action. The coordinator checks eligibility when you request replay.

Run `npm run lint` and `npm run build` to verify the frontend.

The Files tab lists paths from successful file writes in the inspection window. The cluster bar shows heartbeat health and in-flight work.
