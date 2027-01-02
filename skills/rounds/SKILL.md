---
name: rounds
description: Builds something with subagents in a loop. One builds it, fresh ones review and attack it until no real fault turns up, then Opus reads the whole diff and it ships.
argument-hint: "<what to build>"
disable-model-invocation: true
---

# Rounds

    build
    do { review; attack } while (the attack found a real fault)
    read the whole diff, ship

You orchestrate. Each round is a new `sonnet` agent at effort `high` (`xhigh` for a hard task) with an empty context in the same worktree, since whoever made something is a poor judge of it. Without an argument, take what the conversation has settled on.

- **Build**: makes it, with tests, and fits the code around it to the change.
- **Review**: holds the diff against the task. Does it do all that was asked, would the tests fail without it, is it clean and no bigger than it has to be?
- **Attack**: assumes that it is wrong. Writes down what should happen, then uses the thing as its user will: a site in a browser, a tool on real input, a guide by doing only what it says. Reads the code last. `opus` for a wide change.

Review and attack mend the real faults they find, each with a check that failed before.

**A real fault** is one that the user, or whoever changes this next, would meet and mind, and that has been shown. You judge that, since an agent sent to find faults calls whatever it finds real. Three things are reported and left: matters of taste, faults from before this task, unless the task can't be right without mending them, and what can't be tried here. Long loops spend most of their time on those, and mending them brings new faults.

**When it doesn't end**: if a mended fault is back, or the same part keeps breaking, its design is wrong and more rounds won't mend it. Have `opus` redo that part, then start the loop again. After three attacks that each found something, stop and ask the user.

**Before the loop.** Settle matters of taste with the user. Do trivial things yourself. A small fault that is already understood needs only the build and your reading. Several tasks get a worktree each, at most four agents at once, and tasks in the same files go one after the other.

**One brief for all rounds**, in a file: the task in the user's words, what you decided where it is silent, how to run and check it here, and the rules (small commits, no push, no subagents, a report of at most 40 lines). The design is the builder's. Each later round gets that file, its role, and the places in the earlier reports that look doubtful.

**At the end** read the whole diff, the last mendings first, since nobody has seen those. Rounds add and seldom take away, so ask what can go. This reading is Opus at `xhigh`; if the session runs on anything else, an agent does it. A real fault found here goes back into the loop. Then ship as the project does, and tell the user what works, what you chose for them, what is left or untried, which old faults turned up (above all any that lose data), what it cost, and which round found what.

In T3 Code, `delegate_task` with `isolation: "worktree"` starts a task, and `t3_thread_send` with `freshContext: true` its next rounds.
