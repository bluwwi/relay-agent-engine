# Relay dashboard

Start the services from the repository root:

```powershell
docker compose --env-file deploy/.env.example -f deploy/docker-compose.yml up -d --build
```

From `web`, run `npm ci` and `npm run dev`, then open http://localhost:5173. The development proxy forwards coordinator requests to port 8080 and receipt queries to port 8090.

Use **New run** to submit a goal. Press Ctrl+K (Cmd+K on macOS) to search the latest 100 runs. Switch between the board and list, then group by date or status. The sidebar opens worker health and appearance preferences. Each run has a shareable hash URL. Select a task in the tree to inspect its result, worker, and attempt. The Events and Side effects tabs show the latest 200 records of each kind. Receipts come directly from the notifier and last for its process lifetime.

The console polls live services. With a blank model key, workers return their scripted answer. A dead root exposes the replay action. The coordinator checks eligibility when you request replay.

Run `npm run lint` and `npm run build` to verify the frontend.

The Files tab lists paths from successful file writes in the inspection window. The cluster bar shows heartbeat health and in-flight work.
