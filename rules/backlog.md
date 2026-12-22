Open work in a project is kept as [Backlog.md](https://github.com/MrLesk/Backlog.md) tasks: one Markdown file each in the project's `backlog/tasks/`, changed with the `backlog` CLI from the project's folder. What the project is, its status and where it stands is in `backlog/docs/Project.md`, changed with `project-board set`. The board (`project-board`) shows all of it and stores nothing.

- Something left to do gets a task (`backlog task create "Title" -d "Why, and where to start"`), never a line in a TODO, a HANDOFF or a registry. Search first: `backlog search "…"`. Trivial edits need none.
- Working on a task: `backlog task edit ID -s "In Progress"`, then `-s Done --final-summary "What came of it"`. A decision only Jonas can make goes on the task, `backlog task ask ID "…" --author @claude`; the board collects them.
- Labels: `waiting` (for a person or a parcel), `deferred` (not now), `owner` (Jonas's to do), `note` (a note Jonas left on the board for Claude; the project-board skill answers them). A real deadline gets `--due-date`.
- Commit `backlog/` with the work, or on its own. A public repo or someone else's keeps it out of git (`.git/info/exclude`): never commit it there.
- A new project under `~/Desktop/projects`: `project-board init --status active --summary "…"`, with `--local` for a public repo or someone else's. In a Vite+ repo, add `backlog/**` to `fmt.ignorePatterns`.
- A project with its own instructions for tasks (mtg: only the orchestrator creates them) follows those.
