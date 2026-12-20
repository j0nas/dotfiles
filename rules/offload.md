The Windows desktop is linked to T3 Code as **Stationary** (Linux in WSL, 16 threads, 20 GB of memory) for heavy CPU work: long builds, test suites, simulations. Send a job there when it can run on its own and this Mac is busy, or would be with that job on top.

- `t3_environment_links` gives its `environmentId` and whether it answers; `t3_environment_read` shows its load. Outside T3 Code these tools don't exist: run the job here.
- It's often switched off. `stationary wake` turns it on, from the home network only: worth it for a job of 10 minutes or more, else run the job here. A machine woken that way shuts itself down after 20 quiet minutes, unless someone starts using it. If it doesn't wake, run the job here.
- Send it with `delegate_task`: `target` with that `environmentId` and a pinned model, and `isolation: "worktree"`. Agents there use the same Claude quota, so it adds compute only.
- The project must be cloned and registered there (`t3_project_list` with the `environmentId`). mtg is; its `engine/tools/agents/README.md` says how commits travel both ways.
- The agent sees only the task text and what's committed, on Linux x86, with other paths than here. Before using its result, get its commit back and check it here.
