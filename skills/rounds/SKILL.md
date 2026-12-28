---
name: rounds
description: Build something with Sonnet agents in three rounds (author, review, adversarial review), then review the diff yourself and ship.
argument-hint: "<what to build> [two rounds]"
disable-model-invocation: true
---

# Rounds

You orchestrate: agents write, review and mend; you brief, read the diff and ship. Without an argument, take what the conversation has settled on.

**Cut it up.** Bounded tasks, each with a goal, criteria that can be checked, and its own worktree and branch. Settle an open design first, with the user if it is a matter of taste. Do trivial tasks yourself. At most four agents at once, fewer if they build on the same machine or touch the same files.

**Three rounds a task**, each a `sonnet` agent at effort `high` with an empty context in the same worktree, mending what it finds:

1. **Author**: builds it, with tests.
2. **Review**: reads the task and the diff before the author's report. Does it do what the goal says, in every case? Would the tests fail without the change?
3. **Adversarial**: assumes that it is wrong and that the review missed it. Breaks it by running it on real cases, and measures the reported numbers again.

"Two rounds", or a small task: leave out the third. A wide change the user will notice: `opus` for the third, at about three times the price.

**Your brief is what makes a review good.** Read each report, then number the places to dig: what it doubts, left untested or didn't mention, and the real cases you can think of. Every brief also says:

- a fault counts once it is shown, and is mended with a test that failed before;
- small commits, no push, no subagents, a timebox, the project's checks passing at the end;
- a report of at most 40 lines in a file: mended, held, measured, doubts, left. The last message is its substance.

**Then you**: read the whole diff, mend what is left, merge the main branch, run the full checks and ship as the project does. What the rounds left undone becomes a task, or is told to the user.

**Finish** with what works now, what is left and what it cost.

In T3 Code, start each task with `delegate_task` (`isolation: "worktree"`) and send the next rounds to its thread with `t3_thread_send` (`freshContext: true`). Elsewhere, start a new agent in the same worktree for each round.
