Whenever you create a scheduled or always-on job on any machine (launchd agent, cron entry, systemd timer, Windows scheduled task, Hermes cron job), keep its definition committed in a git repo: chezmoi for machine-level setup, otherwise the project's own repo.

- Name Mac jobs `com.jonas.<project>.<job>`.
- Afterwards run `schedules` and confirm the job shows up and its "backed up" column is not `NONE`. It lists the Mac, the Hermes VPS, the media server and the Windows desktop, live.
- Claude cloud scheduled tasks are not in that list; check `/schedule list` for those.
