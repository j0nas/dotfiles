---
name: rounds
description: Build something with Sonnet agents in three rounds (author, review, adversarial review), then review the diff yourself and ship.
argument-hint: "<what to build> [one round | two rounds]"
disable-model-invocation: true
---

# Rounds

You orchestrate: agents write, review and mend; you brief, read the diff and ship. Without an argument, take what the conversation has settled on.

**Cut it up.** Bounded tasks, each with a goal, criteria that can be checked, limits (speed, size, what must stay as it is), and its own worktree and branch. Settle an open design first, with the user if it is a matter of taste. Do trivial tasks yourself. At most four agents at once, fewer if they build on the same machine or touch the same files.

**Three rounds a task**, each a `sonnet` agent at effort `high` with an empty context in the same worktree, mending what it finds:

1. **Author**: builds it, with tests.
2. **Review**: lists from the task alone what must hold, then reads the diff, and the author's report last. Does it do what the goal says, in every case? Would the tests fail without the change?
3. **Adversarial**: assumes that it is wrong and that the review missed it. Runs it on hundreds of real cases by program, writes down all that a user would see or get, sorts that by how often it comes up and judges the common ones first. Lets a program compare what was said with what happened, and before with after. Reads the code last, looks for at least 50 minutes, and ends by reading its own commits as if somebody else had made them.

A fourth round, in the way of the third, only when the third found a grave fault; and so on. In the mtg project such rounds found a grave fault for each 2.70 dollars, and rounds that read the code first one for each 7.87. Most of those faults were older than the task, so a part of the product that was never searched this way can get such a round as a task of its own.

Mending a known, clearly described fault takes only the author: the later rounds are there to find what nobody has described. "Two rounds", or a small task: leave out the third. A wide change the user will notice: `opus` for the third, at about three times the price.

**Your brief decides the price and the quality.** The author's says where to start reading, since finding the place is much of the cost. For a review, read each report, then number the places to dig: what it doubts, left untested or didn't mention, and the real cases you can think of. Every brief also says:

- a fault counts once it is shown, and is mended with a test that failed before;
- small commits, the first as soon as the change works, no push, no subagents, a timebox, the project's checks passing at the end;
- a report of at most 40 lines in a file: mended, held, measured, doubts, left. The last message is its substance.

**Then you**, `opus` at effort `xhigh`: read the whole diff, the last round's mendings above all (they bring faults of their own), mend what is left, merge the main branch, run the full checks and ship as the project does. What the rounds left undone becomes a task, or is told to the user. In a session on another model or effort, an agent with those settings reads the diff and mends, and you ship.

**Finish** with what works now, what is left, what a task cost and which round found what.

In T3 Code, start each task with `delegate_task` (`isolation: "worktree"`) and send the next rounds to its thread with `t3_thread_send` (`freshContext: true`). Elsewhere, start a new agent in the same worktree for each round.
